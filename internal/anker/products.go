package anker

var productNames = map[string]map[string]string{
	"A2687": {
		"en": "Anker Prime Pro 160W",
		"zh": "安克智显充Pro 160W",
	},
}

func productName(model, language string) string {
	names := productNames[model]
	if name := names[language]; name != "" {
		return name
	}
	return names["en"]
}
