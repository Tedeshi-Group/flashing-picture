// Пакет memes — список файлов в каталоге и случайный выбор имени.
package memes

import (
	"crypto/rand" // криптостойкий рандом не обязателен, но равномерность ок
	"fmt"         // ошибки
	"math/big"    // big.Int для выбора индекса
	"os"          // чтение каталога
	"path/filepath" // безопасное соединение путей
	"slices"      // сортировка для стабильного порядка
	"strings"     // ToLower для расширений
)

// расширения, которые отдаём через HTTP и показываем в OBS
var allowed = []string{".png", ".jpg", ".jpeg", ".webp", ".gif"}

// List возвращает только имена файлов (не пути) с подходящим расширением.
func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir) // читаем каталог
	if err != nil {                 // нет папки или прав
		return nil, err // вверх
	}
	var names []string // сюда складываем
	for _, e := range entries { // по элементам
		if e.IsDir() { // пропускаем подпапки
			continue // дальше
		}
		name := e.Name() // имя файла
		ext := strings.ToLower(filepath.Ext(name)) // расширение нижним регистром
		if !slices.Contains(allowed, ext) {        // не картинка для нас
			continue // пропускаем
		}
		names = append(names, name) // добавляем
	}
	slices.Sort(names) // детерминированный порядок
	return names, nil // готово
}

// PickRandom выбирает случайный элемент среза; пустой срез — ошибка.
func PickRandom(files []string) (string, error) {
	if len(files) == 0 { // нечего выбирать
		return "", fmt.Errorf("нет файлов мемов") // сообщение
	}
	nBig, err := rand.Int(rand.Reader, big.NewInt(int64(len(files)))) // индекс
	if err != nil { // редкий сбой чтения /dev/urandom и т.п.
		return "", err // отдаём наверх
	}
	i := int(nBig.Int64()) // int для индексации
	return files[i], nil  // имя файла
}
