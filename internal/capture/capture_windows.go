//go:build windows

// Пакет capture делает захват экрана через WinAPI (GDI BitBlt + CAPTUREBLT).
package capture

import (
	"fmt"    // форматирование текстов ошибок
	"image"  // возвращаем image.Image
	"unsafe" // указатели в WinAPI

	"github.com/kbinani/screenshot" // индексы мониторов и их границы
	"github.com/lxn/win"            // WinAPI обёртки
)

// GrabDisplay захватывает указанный монитор в RGBA.
func GrabDisplay(displayIndex int) (image.Image, error) {
	n := screenshot.NumActiveDisplays() // количество мониторов
	if n <= 0 {                         // мониторы не найдены
		return nil, fmt.Errorf("нет активных дисплеев") // ошибка
	}
	if displayIndex < 0 || displayIndex >= n { // индекс вне диапазона
		return nil, fmt.Errorf("монитор %d вне [0,%d)", displayIndex, n) // ошибка с диапазоном
	}
	b := screenshot.GetDisplayBounds(displayIndex) // прямоугольник монитора
	w := b.Dx()                                    // ширина кадра
	h := b.Dy()                                    // высота кадра
	if w <= 0 || h <= 0 {                          // странный rect
		return nil, fmt.Errorf("некорректный размер кадра %dx%d", w, h) // ошибка
	}
	hdc := win.GetDC(0) // DC всего экрана
	if hdc == 0 {       // не удалось получить DC
		return nil, fmt.Errorf("GetDC failed") // ошибка
	}
	defer win.ReleaseDC(0, hdc) // обязательно освобождаем DC

	memDC := win.CreateCompatibleDC(hdc) // память для offscreen-буфера
	if memDC == 0 {                      // не создался DC
		return nil, fmt.Errorf("CreateCompatibleDC failed") // ошибка
	}
	defer win.DeleteDC(memDC) // освобождаем memory DC

	hbmp := win.CreateCompatibleBitmap(hdc, int32(w), int32(h)) // bitmap нужного размера
	if hbmp == 0 {                                              // не создался bitmap
		return nil, fmt.Errorf("CreateCompatibleBitmap failed") // ошибка
	}
	defer win.DeleteObject(win.HGDIOBJ(hbmp)) // удаляем bitmap

	old := win.SelectObject(memDC, win.HGDIOBJ(hbmp)) // выбираем bitmap в memory DC
	if old == 0 {                                     // select не удался
		return nil, fmt.Errorf("SelectObject failed") // ошибка
	}
	defer win.SelectObject(memDC, old) // возвращаем старый объект

	rop := uint32(win.SRCCOPY | win.CAPTUREBLT) // CAPTUREBLT помогает с layered/overlay окнами
	ok := win.BitBlt(memDC, 0, 0, int32(w), int32(h), hdc, int32(b.Min.X), int32(b.Min.Y), rop)
	if !ok { // копирование не сработало
		return nil, fmt.Errorf("BitBlt failed") // даём ту же понятную ошибку
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h)) // итоговый буфер RGBA
	if len(img.Pix) == 0 {                       // защита на всякий случай
		return img, nil // пустой буфер
	}
	var bi win.BITMAPINFO                                     // структура формата вывода пикселей
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader)) // размер заголовка
	bi.BmiHeader.BiWidth = int32(w)                           // ширина
	bi.BmiHeader.BiHeight = -int32(h)                         // отрицательная высота => top-down порядок строк
	bi.BmiHeader.BiPlanes = 1                                 // всегда 1
	bi.BmiHeader.BiBitCount = 32                              // 32 бита на пиксель
	bi.BmiHeader.BiCompression = win.BI_RGB                   // без компрессии

	rows := win.GetDIBits(memDC, hbmp, 0, uint32(h), &img.Pix[0], &bi, win.DIB_RGB_COLORS)
	if rows == 0 { // не удалось прочитать bitmap
		return nil, fmt.Errorf("GetDIBits failed") // ошибка чтения пикселей
	}

	for i := 0; i < len(img.Pix); i += 4 { // WinAPI отдаёт BGRA, нам нужен RGBA
		img.Pix[i+0], img.Pix[i+2] = img.Pix[i+2], img.Pix[i+0] // меняем B и R местами
		img.Pix[i+3] = 0xFF                                     // делаем альфу непрозрачной
	}
	return img, nil // готовое изображение
}
