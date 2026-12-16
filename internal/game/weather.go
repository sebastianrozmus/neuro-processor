package game

import (
	"slices"
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The sky over the world: four seasons of daysPerSeason each, and a
// weather rolled every morning that changes how far one sees, how fast
// one walks and what the roads hold.

// Weather is the sky of a day.
type Weather string

const (
	WeatherClear Weather = "pogodnie"
	WeatherFog   Weather = "mgła"
	WeatherRain  Weather = "deszcz"
	WeatherHeat  Weather = "upał"
	WeatherSnow  Weather = "śnieżyca"
)

const daysPerSeason = 10

// Seasons names the seasons in order.
var Seasons = []string{"wiosna", "lato", "jesień", "zima"}

// weatherOdds are the chances of each weather in each season, in percent.
var weatherOdds = [][]struct {
	weather Weather
	percent int
}{
	{{WeatherClear, 50}, {WeatherFog, 25}, {WeatherRain, 25}},
	{{WeatherClear, 50}, {WeatherHeat, 35}, {WeatherRain, 15}},
	{{WeatherClear, 35}, {WeatherFog, 35}, {WeatherRain, 30}},
	{{WeatherClear, 40}, {WeatherSnow, 40}, {WeatherFog, 20}},
}

// winterMarkup is where prices settle in winter: everything costs more
// when the roads are shut.
const winterMarkup = 115

// seasonOf is the season a day falls in.
func seasonOf(day int) int {
	return (max(day, 1) - 1) / daysPerSeason % len(Seasons)
}

// seasonNow is the season of the current day, or the world's only one.
func (r *Realm) seasonNow() int {
	if fixed := slices.Index(Seasons, strings.ToLower(strings.TrimSpace(r.world.Season))); fixed >= 0 {
		return fixed
	}

	return seasonOf(r.day)
}

// season names the current season.
func (r *Realm) season() string {
	return Seasons[r.seasonNow()]
}

// winter reports whether it is winter; under the ground it never is.
func (r *Realm) winter() bool {
	return !r.world.Skyless && r.seasonNow() == len(Seasons)-1
}

// usualPercent is how often a world's usual weather holds.
const usualPercent = 65

// rollWeather picks the day's weather for the season, or most days the
// world's usual one: the intro of a city "where it has rained for forty
// days" was told "pogodnie" every morning.
func (r *Realm) rollWeather() {
	// Under the ground the day is as the one before.
	if r.world.Skyless {
		r.weather = WeatherClear

		return
	}

	roll := r.rng.Intn(100)

	if usual := Weather(strings.ToLower(strings.TrimSpace(r.world.Weather))); slices.Contains([]Weather{WeatherFog, WeatherRain, WeatherHeat, WeatherSnow}, usual) {
		if roll < usualPercent {
			r.weather = usual

			return
		}

		roll = r.rng.Intn(100)
	}

	for _, odds := range weatherOdds[r.seasonNow()] {
		if roll < odds.percent {
			r.weather = odds.weather

			return
		}

		roll -= odds.percent
	}

	r.weather = WeatherClear
}

// sky words the season and the weather, or nothing in a world without a
// sky: a mine told "Pora roku: wiosna, pogoda: pogodnie" is no mine.
func (r *Realm) sky() string {
	if r.world.Skyless {
		return ""
	}

	return "Pora roku: " + r.season() + ", pogoda: " + r.weatherWord() + "."
}

// climateWords are the folded stems an intro tells a world's usual sky by,
// when its card names none: "od czterdziestu dni leje", "burze pyłowe".
var climateWords = []struct {
	weather Weather
	stems   []string
}{
	{WeatherRain, []string{"deszcz", "leje", "ulew", "mzawk", "monsun"}},
	{WeatherSnow, []string{"snieg", "sniez", "mroz", "zamiec", "zamieci"}},
	{WeatherHeat, []string{"pustyn", "upal", "skwar", "piask", "piach", "pylow", "pyl ", "marsjan", "wydm"}},
	{WeatherFog, []string{"mgl"}},
}

// climate is the sky a world is known for: as its card says, or as its
// intro tells; empty for a world that says nothing of it.
func (r *Realm) climate() Weather {
	if usual := Weather(strings.ToLower(strings.TrimSpace(r.world.Weather))); slices.Contains([]Weather{WeatherClear, WeatherFog, WeatherRain, WeatherHeat, WeatherSnow}, usual) {
		return usual
	}

	// Stems open a word: "zaleje" is no rain.
	intro := " " + Fold(r.world.Intro) + " "
	for _, climate := range climateWords {
		for _, stem := range climate.stems {
			if strings.Contains(intro, " "+stem) {
				return climate.weather
			}
		}
	}

	return ""
}

// usually words what the sky of a climate usually does.
var usually = map[Weather]string{WeatherRain: "pada", WeatherFog: "wisi mgła", WeatherSnow: "sypie śnieg"}

// weatherWord names the day's weather so that it does not contradict the
// world: the day the dice give clear sky in a city where "it has not
// stopped raining for years" is a break in the rain, and the snow of
// winter on Mars a dust storm (run39 review, 27, 43). The rules play the
// weather rolled; only its name changes.
func (r *Realm) weatherWord() string {
	climate := r.climate()

	switch {
	case r.weather == WeatherSnow && climate == WeatherHeat:
		return "burza pyłowa"
	case r.weather == WeatherClear && usually[climate] != "":
		return "przejaśnienie, choć zwykle " + usually[climate]
	}

	return string(r.weather)
}

// slow reports whether the weather makes every step take two hours.
func (r *Realm) slow() bool {
	return r.weather == WeatherRain || r.weather == WeatherSnow
}

// blind reports whether the weather hides the land beyond one's own tile.
func (r *Realm) blind() bool {
	return r.weather == WeatherFog
}

// weatherNote is what a traveller notices about the weather on the road,
// once a day.
func (r *Realm) weatherNote() string {
	switch r.weather {
	case WeatherFog:
		return "Mgła: widać tylko to, na czym stoisz, a z bieli może wyjść wszystko."
	case WeatherRain:
		return "Deszcz: każdy krok zajmuje dwie godziny."
	case WeatherHeat:
		return "Upał: moc nie wraca w marszu."
	case WeatherSnow:
		if r.climate() == WeatherHeat {
			return "Burza pyłowa: każdy krok zajmuje dwie godziny, a nocą drogi są puste i groźne."
		}

		return "Śnieżyca: każdy krok zajmuje dwie godziny, a nocą drogi są puste i groźne."
	}

	return ""
}

// seasonal dresses places for the season: in winter the open country
// lies under snow.
func (r *Realm) seasonal(places []world.PlaceSpec) []world.PlaceSpec {
	if !r.winter() {
		return places
	}

	dressed := append([]world.PlaceSpec(nil), places...)
	for index := range dressed {
		switch dressed[index].Terrain {
		case "plains", "forest", "swamp":
			dressed[index].Terrain = "snow"
		}
	}

	return dressed
}
