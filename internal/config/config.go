// Пакет config читает флаги командной строки и держит настройки приложения.
package config

import (
	"flag"    // стандартный разбор CLI-флагов
	"strconv" // преобразование номера порта в строку
	"time"    // длительности для плавности на клиенте
)

// Config — все параметры, которые нужны main и серверу.
type Config struct {
	Addr          string        // HTTP-адрес, например ":9876"
	ImagesDir     string        // каталог с мемами
	Monitor       int           // индекс монитора для screenshot
	SampleFPS     float64       // как часто снимать и анализировать кадр
	BrightRGB     uint8         // порог «почти белый» по каждому каналу
	DownW         int           // ширина даунскейла для анализа
	DownH         int           // высота даунскейла
	HighFrac      float64       // верхняя граница доли белых пикселей (маппинг opacity)
	LowFrac       float64       // нижняя граница — ниже считаем полностью прозрачным
	EnterFrames   int           // сколько кадров подряд «выше порога входа» для старта эпизода флеша
	ExitFrames    int           // сколько кадров подряд «ниже порога выхода» для конца эпизода
	EnterFrac     float64       // доля белого, с которой начинаем отсчёт входа в эпизод
	ExitFrac      float64       // доля белого, ниже которой считаем выход из эпизода
	OpacityRise   float64       // коэффициент сглаживания на росте opacity (0..1, больше = быстрее рост)
	OpacityFall   float64       // коэффициент сглаживания на спаде opacity (0..1, больше = быстрее спад)
	OpacitySmooth time.Duration // CSS-плавность между тиками на overlay
}

// Parse разбирает os.Args и возвращает заполненную структуру.
func Parse() *Config {
	// значения по умолчанию подбираются грубо; их можно крутить флагами
	port := flag.Int("port", 9876, "порт HTTP/WebSocket (localhost)")
	images := flag.String("images", "./images", "папка с мемами (png/jpg/webp/gif)")
	mon := flag.Int("monitor", 0, "индекс монитора (0 — первый)")
	fps := flag.Float64("fps", 15, "частота захвата и анализа кадров")
	bright := flag.Uint("bright", 240, "порог RGB: пиксель «белый», если R,G,B >= этого значения")
	dw := flag.Int("downw", 320, "ширина даунскейла для анализа")
	dh := flag.Int("downh", 180, "высота даунскейла")
	high := flag.Float64("high", 0.82, "верхняя доля белых пикселей (1.0 = весь кадр белый)")
	low := flag.Float64("low", 0.28, "нижняя доля — в маппинге opacity даёт ~0")
	entF := flag.Int("enter-frames", 2, "кадров подряд с белым >= enter-frac, чтобы начать эпизод флеша")
	exF := flag.Int("exit-frames", 2, "кадров подряд с белым <= exit-frac, чтобы закончить эпизод")
	entFrac := flag.Float64("enter-frac", 0.88, "порог доли белого для накопления enter-frames")
	exFrac := flag.Float64("exit-frac", 0.42, "порог доли белого для накопления exit-frames")
	entPct := flag.Float64("enter-white-pct", -1, "если >=0: порог входа в эпизод в процентах белого (0..100), приоритетнее enter-frac")
	exPct := flag.Float64("exit-white-pct", -1, "если >=0: порог выхода из эпизода в процентах белого (0..100), приоритетнее exit-frac")
	opRise := flag.Float64("opacity-rise", 0.75, "сглаживание роста opacity (0..1): выше = быстрее реакция на вспышку")
	opFall := flag.Float64("opacity-fall", 0.12, "сглаживание спада opacity (0..1): ниже = длиннее затухание")
	opMs := flag.Int("opacity-smooth-ms", 120, "длительность CSS transition opacity на overlay (мс)")
	flag.Parse()             // выполняем разбор после объявления всех флагов
	enterFracVal := *entFrac // по умолчанию берём дробный флаг
	exitFracVal := *exFrac   // по умолчанию берём дробный флаг
	if *entPct >= 0 {        // если пользователь задал проценты
		enterFracVal = clamp01(*entPct / 100.0) // переводим проценты в долю 0..1
	}
	if *exPct >= 0 { // если пользователь задал проценты
		exitFracVal = clamp01(*exPct / 100.0) // переводим проценты в долю 0..1
	}
	return &Config{
		Addr:          ":" + strconv.Itoa(*port),               // собираем ":9876"
		ImagesDir:     *images,                                 // путь к мемам
		Monitor:       *mon,                                    // какой монитор
		SampleFPS:     *fps,                                    // целевая частота
		BrightRGB:     uint8(*bright),                          // uint8 от uint
		DownW:         *dw,                                     // ширина
		DownH:         *dh,                                     // высота
		HighFrac:      *high,                                   // верх порога градиента opacity
		LowFrac:       *low,                                    // низ порога градиента opacity
		EnterFrames:   *entF,                                   // гистерезис входа
		ExitFrames:    *exF,                                    // гистерезис выхода
		EnterFrac:     enterFracVal,                            // уровень для входа
		ExitFrac:      exitFracVal,                             // уровень для выхода
		OpacityRise:   clamp01(*opRise),                        // сглаживание роста
		OpacityFall:   clamp01(*opFall),                        // сглаживание спада
		OpacitySmooth: time.Duration(*opMs) * time.Millisecond, // переводим мс в Duration
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
