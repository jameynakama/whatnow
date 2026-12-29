package chores

import "github.com/jameynakama/whatnow/internal/domain"

// Preset is a suggested chore, with a sensible interval to start from.
type Preset struct {
	Title      string      `json:"title"`
	EveryDays  int         `json:"every_days"`
	Effort     domain.Size `json:"effort"`
	MessFactor int         `json:"mess_factor"`
}

// RoomType is a kind of room and the chores it usually needs.
type RoomType struct {
	Name   string   `json:"name"`
	Chores []Preset `json:"chores"`
}

// RoomTypes are what adding a room offers.
var RoomTypes = []RoomType{
	{"Kitchen", []Preset{
		{"Wipe counters", 1, domain.SizeS, 2},
		{"Dishes", 1, domain.SizeS, 3},
		{"Sweep", 3, domain.SizeS, 2},
		{"Clean sink", 7, domain.SizeS, 2},
		{"Mop", 14, domain.SizeM, 2},
		{"Wipe appliances", 14, domain.SizeS, 1},
		{"Clean out fridge", 30, domain.SizeM, 2},
		{"Clean oven", 90, domain.SizeM, 1},
	}},
	{"Bathroom", []Preset{
		{"Toilet", 7, domain.SizeS, 3},
		{"Sink and counter", 7, domain.SizeS, 2},
		{"Mirror", 14, domain.SizeS, 1},
		{"Shower or tub", 14, domain.SizeM, 3},
		{"Mop", 14, domain.SizeS, 2},
		{"Wash towels", 7, domain.SizeS, 2},
	}},
	{"Bedroom", []Preset{
		{"Change sheets", 14, domain.SizeS, 3},
		{"Vacuum", 14, domain.SizeS, 2},
		{"Dust", 30, domain.SizeS, 1},
		{"Tidy surfaces", 7, domain.SizeS, 2},
	}},
	{"Living room", []Preset{
		{"Tidy up", 3, domain.SizeS, 2},
		{"Vacuum", 7, domain.SizeM, 3},
		{"Dust", 14, domain.SizeS, 1},
		{"Vacuum couch", 30, domain.SizeS, 1},
	}},
	{"Office", []Preset{
		{"Clear desk", 7, domain.SizeS, 2},
		{"Vacuum", 14, domain.SizeS, 2},
		{"Dust", 30, domain.SizeS, 1},
	}},
	{"Laundry", []Preset{
		{"Laundry", 7, domain.SizeM, 3},
		{"Wipe machines", 30, domain.SizeS, 1},
		{"Clean washer", 60, domain.SizeS, 1},
	}},
	{"Entryway", []Preset{
		{"Sweep", 7, domain.SizeS, 2},
		{"Tidy shoes and coats", 7, domain.SizeS, 1},
	}},
	{"Pet area", []Preset{
		{"Refresh food and water dishes", 1, domain.SizeS, 3},
		{"Change liner or litter", 3, domain.SizeS, 3},
		{"Deep clean", 30, domain.SizeM, 3},
	}},
	{"Whole home", []Preset{
		{"Take out trash", 3, domain.SizeS, 3},
		{"Windows", 90, domain.SizeL, 1},
		{"Baseboards", 90, domain.SizeL, 1},
	}},
}
