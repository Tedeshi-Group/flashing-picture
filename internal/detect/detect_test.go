package detect

import (
	"image"      // создание тестовых картинок
	"image/color" // заполнение цветом
	"testing"    // фреймворк тестов
)

func TestBrightFraction_allWhite(t *testing.T) {
	// квадрат 10x10 белый непрозрачный
	img := image.NewRGBA(image.Rect(0, 0, 10, 10)) // буфер
	for y := 0; y < 10; y++ {                       // строки
		for x := 0; x < 10; x++ { // столбцы
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255}) // белый
		}
	}
	f := BrightFraction(img, 240) // порог 240
	if f < 0.999 {                // ожидаем почти 1
		t.Fatalf("white: got %v", f) // падаем с фактическим значением
	}
}

func TestBrightFraction_allBlack(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 10, 10)) // чёрный
	f := BrightFraction(img, 240)                  // порог высокий
	if f > 0.001 {                                 // почти ноль
		t.Fatalf("black: got %v", f) // ошибка
	}
}

func TestOpacityFromFraction(t *testing.T) {
	if o := OpacityFromFraction(0.5, 0.0, 1.0); o < 0.49 || o > 0.51 { // середина
		t.Fatalf("mid: %v", o) // неверно
	}
	if o := OpacityFromFraction(0.0, 0.2, 0.8); o != 0 { // ниже low
		t.Fatalf("below: %v", o) // должно быть 0
	}
	if o := OpacityFromFraction(1.0, 0.2, 0.8); o != 1 { // выше high
		t.Fatalf("above: %v", o) // должно быть 1
	}
}

func TestDownscaleNearest_size(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 50)) // прямоугольник
	dst := DownscaleNearest(src, 10, 5)               // уменьшаем
	if dst.Bounds().Dx() != 10 || dst.Bounds().Dy() != 5 { // размеры
		t.Fatalf("bounds: %v", dst.Bounds()) // неверный размер
	}
}
