// Пакет detect даунскейлит кадр и считает долю «белых» пикселей.
package detect

import (
	"image"       // интерфейс Image и Rectangle
	"image/color" // RGBA64 для At()
)

// DownscaleNearest уменьшает изображение методом ближайшего соседа (быстро, грубо).
func DownscaleNearest(src image.Image, dw, dh int) *image.RGBA {
	// если размеры нулевые — возвращаем пустое изображение
	if dw <= 0 || dh <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 0, 0)) // пустой RGBA
	}
	b := src.Bounds()                              // границы исходника
	sw, sh := b.Dx(), b.Dy()                       // ширина/высота источника
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh)) // буфер назначения
	for y := 0; y < dh; y++ {                      // по строкам выхода
		sy := y * sh / dh // координата Y в источнике (nearest)
		for x := 0; x < dw; x++ { // по столбцам выхода
			sx := x * sw / dw // координата X в источнике
			c := src.At(b.Min.X+sx, b.Min.Y+sy) // цвет пикселя источника
			r, g, bch, a := c.RGBA()            // 16-битные компоненты
			dst.SetRGBA(x, y, color.RGBA{ // записываем 8-бит (старшие 8 бит из RGBA64)
				R: uint8(r >> 8), // красный
				G: uint8(g >> 8), // зелёный
				B: uint8(bch >> 8), // синий
				A: uint8(a >> 8), // альфа
			})
		}
	}
	return dst // готовый даунскейл
}

// BrightFraction возвращает долю пикселей, у которых R,G,B >= bright и A > 0.
func BrightFraction(rgba *image.RGBA, bright uint8) float64 {
	b := rgba.Bounds() // границы
	n := 0             // счётчик «белых»
	t := 0             // счётчик непрозрачных
	for y := b.Min.Y; y < b.Max.Y; y++ { // строки
		for x := b.Min.X; x < b.Max.X; x++ { // столбцы
			i := rgba.PixOffset(x, y) // смещение в Pix
			a := rgba.Pix[i+3]        // альфа байт
			if a == 0 {               // полностью прозрачные пропускаем
				continue // следующий пиксель
			}
			t++ // учитываем в знаменателе
			r := rgba.Pix[i+0] // R
			g := rgba.Pix[i+1] // G
			bch := rgba.Pix[i+2] // B
			if r >= bright && g >= bright && bch >= bright { // все каналы высокие
				n++ // белый пиксель
			}
		}
	}
	if t == 0 { // нечего делить
		return 0 // считаем 0
	}
	return float64(n) / float64(t) // доля белых среди непрозрачных
}

// OpacityFromFraction линейно маппит frac в [0,1] между low и high.
func OpacityFromFraction(frac, low, high float64) float64 {
	if high <= low { // вырожденный случай — избегаем деления на ноль
		if frac >= high { // выше верхней границы
			return 1 // полная непрозрачность
		}
		return 0 // иначе прозрачно
	}
	t := (frac - low) / (high - low) // линейная интерполяция
	if t < 0 {                       // ниже диапазона
		return 0 // полностью прозрачно
	}
	if t > 1 { // выше диапазона
		return 1 // полностью видно
	}
	return t // промежуточное значение
}
