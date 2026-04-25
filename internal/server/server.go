// Пакет server поднимает HTTP (оверлей + раздача мемов) и WebSocket для OBS.
package server

import (
	_ "embed"        // директива go:embed
	"encoding/json"  // JSON в WebSocket
	"html/template"  // подстановка TransitionMS в overlay
	"log"            // логирование ошибок WS
	"net/http"       // сервер
	"net/url"        // PathEscape для имён файлов
	"os"             // Open для ServeFile
	"path/filepath"  // Join, Abs, безопасность путей
	"strings"        // проверка имени файла
	"sync"           // мьютекс на клиентов

	"github.com/gorilla/websocket" // WebSocket
)

//go:embed overlay.html
var overlayRaw string // встроенный шаблон как строка

// Hub рассылает сообщения всем подключённым браузерам OBS.
type Hub struct {
	mu      sync.Mutex              // защита карты
	clients map[*websocket.Conn]bool // активные соединения
	upgrader websocket.Upgrader     // настройка апгрейда HTTP→WS
}

// NewHub создаёт пустой хаб с разрешённым origin localhost (OBS грузит с 127.0.0.1).
func NewHub() *Hub {
	return &Hub{
		clients: make(map[*websocket.Conn]bool), // пустая карта
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { // проверка Origin
				return true // локальный сервис — пускаем всех (OBS / браузер)
			},
		},
	}
}

// Register добавляет соединение в рассылку.
func (h *Hub) Register(c *websocket.Conn) {
	h.mu.Lock()                 // берём лок
	defer h.mu.Unlock()         // отпускаем в конце
	h.clients[c] = true         // кладём клиента
}

// Unregister убирает соединение.
func (h *Hub) Unregister(c *websocket.Conn) {
	h.mu.Lock()          // лок
	defer h.mu.Unlock()  // unlock
	delete(h.clients, c) // удаляем ключ
}

// BroadcastJSON сериализует v и шлёт всем; ошибки записи игнорируем (мертвые сокеты).
func (h *Hub) BroadcastJSON(v any) {
	b, err := json.Marshal(v) // в байты JSON
	if err != nil {           // редкий сбой типов
		return // тихо выходим
	}
	h.mu.Lock()                       // лок на итерацию
	defer h.mu.Unlock()               // defer unlock
	for c := range h.clients {        // по клиентам
		_ = c.WriteMessage(websocket.TextMessage, b) // текстовый фрейм JSON
	}
}

// OverlayMessage — одно сообщение тика для браузера.
type OverlayMessage struct {
	Meme    string  `json:"meme,omitempty"`    // относительный URL мема
	Opacity float64 `json:"opacity"`           // 0..1 непрозрачность
}

// Server держит корень мемов и шаблон оверлея.
type Server struct {
	ImagesDir     string       // абсолютный или относительный каталог мемов
	Hub           *Hub         // рассылка
	overlayTmpl   *template.Template // скомпилированный шаблон
}

// NewServer парсит шаблон overlay и возвращает Server.
func NewServer(imagesDir string) (*Server, error) {
	t, err := template.New("overlay").Parse(overlayRaw) // парсим строку
	if err != nil {                                     // синтаксическая ошибка
		return nil, err // наверх
	}
	return &Server{
		ImagesDir:   imagesDir, // сохраняем путь
		Hub:         NewHub(),  // новый хаб
		overlayTmpl: t,         // шаблон
	}, nil // ок
}

// ServeOverlay рендерит HTML с подставленной длительностью transition.
func (s *Server) ServeOverlay(w http.ResponseWriter, transitionMS int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8") // тип ответа
	_ = s.overlayTmpl.Execute(w, map[string]any{ // данные в шаблон
		"TransitionMS": transitionMS, // миллисекунды для CSS
	})
}

// safeMemeFile возвращает абсолютный путь к файлу только если он внутри root.
func safeMemeFile(root, name string) (string, error) {
	if name == "" || strings.Contains(name, "..") { // пустое или попытка выйти вверх
		return "", os.ErrNotExist // 404
	}
	if strings.ContainsAny(name, `/\`) { // подпути запрещены — только basename
		return "", os.ErrNotExist // 404
	}
	full := filepath.Join(root, name)  // склеиваем
	absRoot, err := filepath.Abs(root) // абсолютный корень
	if err != nil {                    // ошибка пути
		return "", err // вверх
	}
	absFull, err := filepath.Abs(full) // абсолютный файл
	if err != nil {                    // ошибка
		return "", err // вверх
	}
	rel, err := filepath.Rel(absRoot, absFull) // относительный путь root→file
	if err != nil {                            // файл вне root
		return "", os.ErrNotExist // 404
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) { // выход из каталога
		return "", os.ErrNotExist // 404
	}
	return absFull, nil // безопасный путь
}

// RegisterRoutes вешает обработчики на mux (или DefaultServeMux).
func (s *Server) RegisterRoutes(mux *http.ServeMux, transitionMS int) {
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { // корень
		if r.URL.Path != "/" { // только точный "/"
			http.NotFound(w, r) // 404
			return              // стоп
		}
		s.ServeOverlay(w, transitionMS) // отдаём HTML
	})
	mux.HandleFunc("/memes/", func(w http.ResponseWriter, r *http.Request) { // статика мемов
		name := strings.TrimPrefix(r.URL.Path, "/memes/") // имя после префикса
		name, err := url.PathUnescape(name)               // декодируем %20
		if err != nil {                                   // битый escape
			http.NotFound(w, r) // 404
			return              // стоп
		}
		path, err := safeMemeFile(s.ImagesDir, name) // безопасный путь
		if err != nil {                              // не найдено / небезопасно
			http.NotFound(w, r) // 404
			return              // стоп
		}
		fi, err := os.Stat(path) // есть ли файл
		if err != nil || fi.IsDir() { // нет или каталог
			http.NotFound(w, r) // 404
			return              // стоп
		}
		http.ServeFile(w, r, path) // отдаём файл как есть
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) { // WebSocket
		c, err := s.Hub.upgrader.Upgrade(w, r, nil) // апгрейд
		if err != nil {                             // не вышло
			log.Println("ws upgrade:", err) // в лог
			return                          // стоп
		}
		s.Hub.Register(c) // регистрируем
		go func() {       // горутина чтения пинга/закрытия
			defer s.Hub.Unregister(c) // снимаем при выходе
			defer c.Close()           // закрываем сокет
			for {                     // читаем до ошибки
				if _, _, err := c.ReadMessage(); err != nil { // клиент отвалился
					return // выходим
				}
			}
		}()
	})
}
