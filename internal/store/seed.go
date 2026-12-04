package store

// SampleParams are the local preview parameter sets shipped with the workbench.
// They are purely static data and never contain runtime user values.
type ParamSet struct {
	Name   string         `json:"name"`
	Params map[string]any `json:"params"`
}

// Seed builds the initial document and preview parameter sets.
func Seed() (*Document, []ParamSet) {
	doc := &Document{
		Version:       1,
		DefaultLocale: "en",
		Locales:       []string{"en", "zh", "ru", "ar", "fr"},
		Messages: []Message{
			{
				Key: "greeting",
				Messages: map[string]string{
					"en": "Hello {name}, welcome back!",
					"zh": "你好，{name}，欢迎回来！",
					"ru": "Привет, {name}! С возвращением!",
					"ar": "مرحبا {name}، بعودتك!",
					"fr": "Bonjour {name}, bon retour !",
				},
			},
			{
				Key: "inbox",
				Messages: map[string]string{
					"en": "{count, plural, =0 {No messages} one {# message} other {# messages}} for {name}",
					"zh": "{name}，您有 {count} 条消息",
					"ru": "{count, plural, one {# сообщение} few {# сообщения} many {# сообщений} other {# сообщения}} для {name}",
					"ar": "{count, plural, zero {لا رسائل} one {رسالة واحدة} two {رسالتان} few {# رسائل} many {# رسالة} other {# رسالة}} لـ {name}",
					"fr": "{count, plural, one {# message} other {# messages}} pour {name}",
				},
			},
			{
				Key: "invite",
				Messages: map[string]string{
					"en": "{gender, select, male {He invited {guest}} female {She invited {guest}} other {They invited {guest}}}",
					"zh": "{gender, select, male {他邀请了 {guest}} female {她邀请了 {guest}} other {他们邀请了 {guest}}}",
					"ru": "{gender, select, male {Он пригласил {guest}} female {Она пригласила {guest}} other {Они пригласили {guest}}}",
					"ar": "{gender, select, male {دعا {guest}} female {دعت {guest}} other {دعوا {guest}}}",
					"fr": "{gender, select, male {Il a invité {guest}} female {Elle a invité {guest}} other {Ils ont invité {guest}}}",
				},
			},
			{
				Key: "nested.event",
				Messages: map[string]string{
					"en": "{count, plural, one {{gender, select, male {He has one task in {place}} female {She has one task in {place}} other {They have one task in {place}}}} other {{gender, select, male {He has # tasks in {place}} female {She has # tasks in {place}} other {They have # tasks in {place}}}}}",
					"zh": "{gender, select, male {他在 {place} 有 {count} 个任务} female {她在 {place} 有 {count} 个任务} other {他们在 {place} 有 {count} 个任务}}",
					"ru": "{count, plural, one {{gender, select, male {У него одна задача в {place}} female {У неё одна задача в {place}} other {У них одна задача в {place}}}} other {{gender, select, male {У него # задач в {place}} female {У неё # задач в {place}} other {У них # задач в {place}}}}}",
					"ar": "{count, plural, one {{gender, select, male {لديه مهمة واحدة في {place}} female {لديها مهمة واحدة في {place}} other {لديهم مهمة واحدة في {place}}}} other {{gender, select, male {لديه # مهام في {place}} female {لديها # مهام في {place}} other {لديهم # مهام في {place}}}}}",
					"fr": "{count, plural, one {{gender, select, male {Il a une tâche à {place}} female {Elle a une tâche à {place}} other {Ils ont une tâche à {place}}}} other {{gender, select, male {Il a # tâches à {place}} female {Elle a # tâches à {place}} other {Ils ont # tâches à {place}}}}}",
				},
			},
			{
				Key: "broken.sample",
				Messages: map[string]string{
					"en": "This {name has an unclosed brace and {count, plural, one {x}",
					"zh": "这是 {合法的} 示例",
				},
			},
		},
	}
	sets := []ParamSet{
		{Name: "zero", Params: map[string]any{"count": 0, "name": "Ada", "gender": "female", "guest": "Lin", "place": "Beijing", "toy": "ball"}},
		{Name: "one", Params: map[string]any{"count": 1, "name": "Ada", "gender": "female", "guest": "Lin", "place": "Beijing", "toy": "ball"}},
		{Name: "few", Params: map[string]any{"count": 3, "name": "Sam", "gender": "male", "guest": "Moe", "place": "Moscow", "toy": "kite"}},
		{Name: "many", Params: map[string]any{"count": 11, "name": "Sam", "gender": "male", "guest": "Moe", "place": "Cairo", "toy": "kite"}},
	}
	return doc, sets
}
