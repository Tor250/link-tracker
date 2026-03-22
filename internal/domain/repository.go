package domain

type LinkRepository interface {
	Add(link Link) error
	Remove(chatID int64, url string) error
	List(chatID int64, tag *string) ([]Link, error)
	FindByURL(url string) ([]Link, error)
	ListAll() ([]Link, error)
}

type ChatRepository interface {
	Add(chatID int64) error
	Remove(chatID int64) error
	Exists(chatID int64) (bool, error)
}
