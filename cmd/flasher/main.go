// Программа flasher: детектирует белый экран (флеш в CS2) и шлёт в OBS браузер-оверлей.
package main

import (
	"log"           // логирование
	"net/http"      // HTTP-сервер
	"net/url"       // PathEscape для URL мема
	"os"            // MkdirAll
	"path/filepath" // Abs для каталога картинок
	"strconv"       // nano в строку для cache-bust
	"time"          // тикер захвата

	"flashing-picture/internal/capture" // снимок монитора
	"flashing-picture/internal/config"  // флаги CLI
	"flashing-picture/internal/detect"  // доля белого и opacity
	"flashing-picture/internal/memes"   // список и случайный файл
	"flashing-picture/internal/server"  // WebSocket + HTML
)

func main() {
	cfg := config.Parse() // читаем флаги
	// создаём каталог мемов, если его ещё нет (права rwxr-xr-x)
	if err := os.MkdirAll(cfg.ImagesDir, 0o755); err != nil {
		log.Fatal("mkdir images: ", err) // без папки дальше нет смысла
	}
	absImages, err := filepath.Abs(cfg.ImagesDir) // абсолютный путь для раздачи файлов
	if err != nil {
		log.Fatal("abs images: ", err) // редкая ошибка пути
	}
	srv, err := server.NewServer(absImages) // поднимаем логику HTTP/WS
	if err != nil {
		log.Fatal("server: ", err) // шаблон overlay сломан
	}
	mux := http.NewServeMux()                   // маршрутизатор
	ms := int(cfg.OpacitySmooth.Milliseconds()) // миллисекунды плавности opacity в CSS
	srv.RegisterRoutes(mux, ms)                 // вешаем /, /memes/, /ws
	// стартуем HTTP в фоне
	go func() {
		host := "127.0.0.1" + cfg.Addr // человекочитаемый URL для OBS
		log.Printf("OBS Browser Source: http://%s/ (прозрачный фон включи в свойствах)", host)
		if err := http.ListenAndServe(cfg.Addr, mux); err != nil { // слушаем :port
			log.Fatal("listen: ", err) // порт занят и т.д.
		}
	}()
	// период между кадрами анализа
	interval := time.Duration(float64(time.Second) / cfg.SampleFPS) // например 15 FPS
	tick := time.NewTicker(interval)                                // равномерные тики
	defer tick.Stop()                                               // освободим при выходе
	var enterCount int                                              // подряд идущие кадры «входа» в флеш
	var exitCount int                                               // подряд идущие кадры «выхода»
	var episode bool                                                // мы внутри эпизода флеша (уже выбрали мем)
	currentMeme := ""                                               // относительный URL последнего выбранного мема
	lastSentMeme := ""                                              // чтобы не слать повторно тот же src в WS
	lastCaptureErrLog := time.Time{}                                // когда последний раз писали capture-ошибку
	captureErrBurst := 0                                            // сколько capture-ошибок пришло в текущем окне
	smoothOpacity := 0.0                                            // сглаженная opacity: её отправляем в OBS
	const enterOpacityTrigger = 0.75                                // запасной триггер входа по opacity (когда frac чуть ниже enter-frac)
	const exitOpacityTrigger = 0.08                                 // запасной триггер выхода по opacity
	for range tick.C {                                              // бесконечный цикл по тикеру
		img, err := capture.GrabDisplay(cfg.Monitor) // снимаем экран
		if err != nil {                              // нет доступа к монитору
			captureErrBurst++ // увеличиваем счётчик подряд идущих ошибок
			now := time.Now() // текущее время для троттлинга логов
			// Логируем не чаще раза в 2 секунды, чтобы не заспамить терминал.
			if lastCaptureErrLog.IsZero() || now.Sub(lastCaptureErrLog) >= 2*time.Second {
				log.Printf("capture: %v (повторов за окно: %d)", err, captureErrBurst)
				lastCaptureErrLog = now // запоминаем точку лога
				captureErrBurst = 0     // сбрасываем окно повторов
			}
			continue // следующий тик
		}
		captureErrBurst = 0                                                          // после успешного кадра очищаем счётчик ошибок
		small := detect.DownscaleNearest(img, cfg.DownW, cfg.DownH)                  // уменьшаем для скорости
		frac := detect.BrightFraction(small, cfg.BrightRGB)                          // доля белых пикселей 0..1
		targetOpacity := detect.OpacityFromFraction(frac, cfg.LowFrac, cfg.HighFrac) // целевая opacity из белизны кадра
		alpha := cfg.OpacityFall                                                     // по умолчанию считаем, что это спад
		if targetOpacity > smoothOpacity {                                           // если целевая выше текущей
			alpha = cfg.OpacityRise // на подъёме реагируем другим коэффициентом
		}
		smoothOpacity = smoothOpacity + alpha*(targetOpacity-smoothOpacity)                                 // EMA-сглаживание
		log.Printf("analyze: white=%.1f%% target=%.2f smooth=%.2f", frac*100, targetOpacity, smoothOpacity) // отладка каждого кадра
		enterByFrac := frac >= cfg.EnterFrac                                                                // стандартный вход по доле белого
		enterByOpacity := smoothOpacity >= enterOpacityTrigger                                              // запасной вход по высокой opacity
		if enterByFrac || enterByOpacity {                                                                  // если выполнен любой критерий входа
			enterCount++ // накапливаем
		} else {
			enterCount = 0 // сбрасываем серию
		}
		exitByFrac := frac <= cfg.ExitFrac                   // стандартный выход по доле белого
		exitByOpacity := smoothOpacity <= exitOpacityTrigger // запасной выход по почти нулевой opacity
		if exitByFrac || exitByOpacity {                     // если выполнен любой критерий выхода
			exitCount++ // накапливаем выход
		} else {
			exitCount = 0 // серия прервалась
		}
		if !episode && enterCount >= cfg.EnterFrames { // подтверждённый старт флеша
			episode = true                     // включаем эпизод
			list, err := memes.List(absImages) // читаем имена файлов
			if err != nil {                    // каталог недоступен
				log.Println("memes list:", err) // в лог
				currentMeme = ""                // без картинки
			} else if pick, err := memes.PickRandom(list); err != nil { // пусто или рандом сбой
				log.Println("memes pick:", err) // предупреждение
				currentMeme = ""                // нечего показывать
			} else {
				// уникальный query ломает кэш OBS при новом эпизоде
				currentMeme = "/memes/" + url.PathEscape(pick) + "?t=" + strconv.FormatInt(time.Now().UnixNano(), 10)
				log.Printf("episode:on meme=%s", currentMeme) // удобно видеть, что мем реально выбран
			}
		}
		if episode && exitCount >= cfg.ExitFrames { // эпизод закончился по гистерезису
			episode = false            // ждём следующего флеша
			log.Println("episode:off") // отладка выхода из эпизода
		}
		msg := server.OverlayMessage{Opacity: smoothOpacity} // всегда шлём сглаженную непрозрачность
		// Пока картинка может быть видимой, дублируем Meme в каждом тике:
		// это лечит кейс, когда OBS/браузер подключился уже после выбора currentMeme.
		if currentMeme != "" && smoothOpacity > 0.01 { // при видимом оверлее всегда указываем src
			msg.Meme = currentMeme // клиент гарантированно знает текущий URL картинки
		} else if currentMeme != lastSentMeme { // иначе шлём только при смене URL
			msg.Meme = currentMeme // может быть и пустым при сбросе
		}
		lastSentMeme = currentMeme  // синхронизируем последнее отправленное значение
		srv.Hub.BroadcastJSON(&msg) // рассылаем всем браузерам OBS
	}
}
