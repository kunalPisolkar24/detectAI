package chat

type ChatHistoryInput struct {
	OwnerID string
	ChatID  string
	Cursor  string
	Limit   int
}
