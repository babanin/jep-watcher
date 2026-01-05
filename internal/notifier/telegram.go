package notifier

import (
	"fmt"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/ivanfetch/jep-watcher/internal/detector"
	"github.com/ivanfetch/jep-watcher/internal/storage"
)

type TelegramNotifier struct {
	bot     *tgbotapi.BotAPI
	chatID  int64
	baseURL string
}

func NewTelegram(botToken string, chatID int64, baseURL string) (*TelegramNotifier, error) {
	bot, err := tgbotapi.NewBotAPI(botToken)
	if err != nil {
		return nil, fmt.Errorf("create telegram bot: %w", err)
	}

	return &TelegramNotifier{
		bot:     bot,
		chatID:  chatID,
		baseURL: baseURL,
	}, nil
}

func (n *TelegramNotifier) NotifyNewJEP(entry *storage.JEPEntry, summary string) error {
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("*New JEP: JEP %d*\n", entry.Number))
	msg.WriteString(escapeMarkdown(entry.Title))
	msg.WriteString("\n")
	msg.WriteString(fmt.Sprintf("Status: %s\n", entry.Status))

	if summary != "" {
		msg.WriteString("\n")
		msg.WriteString(escapeMarkdown(summary))
		msg.WriteString("\n")
	}

	msg.WriteString(fmt.Sprintf("\n[Read more](%s/%d)", n.baseURL, entry.Number))

	return n.send(msg.String())
}

func (n *TelegramNotifier) NotifyStatusChange(event detector.ChangeEvent) error {
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("*Status Change: JEP %d*\n", event.JEPNumber))
	msg.WriteString(escapeMarkdown(event.JEPTitle))
	msg.WriteString("\n")
	msg.WriteString(fmt.Sprintf("%s -> %s", event.OldValue, event.NewValue))
	msg.WriteString(fmt.Sprintf("\n\n[Read more](%s/%d)", n.baseURL, event.JEPNumber))

	return n.send(msg.String())
}

func (n *TelegramNotifier) NotifyContentChange(event detector.ChangeEvent, summary string) error {
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("*Content Updated: JEP %d*\n", event.JEPNumber))
	msg.WriteString(escapeMarkdown(event.JEPTitle))

	if summary != "" {
		msg.WriteString("\n\n")
		msg.WriteString(escapeMarkdown(summary))
	}

	msg.WriteString(fmt.Sprintf("\n\n[Read more](%s/%d)", n.baseURL, event.JEPNumber))

	return n.send(msg.String())
}

func (n *TelegramNotifier) NotifyWithdrawn(event detector.ChangeEvent) error {
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("*JEP Withdrawn: JEP %d*\n", event.JEPNumber))
	msg.WriteString(escapeMarkdown(event.JEPTitle))
	msg.WriteString("\n")
	msg.WriteString(fmt.Sprintf("Previous status: %s", event.OldValue))

	return n.send(msg.String())
}

func (n *TelegramNotifier) send(text string) error {
	msg := tgbotapi.NewMessage(n.chatID, text)
	msg.ParseMode = tgbotapi.ModeMarkdown
	msg.DisableWebPagePreview = true

	_, err := n.bot.Send(msg)
	if err != nil {
		return fmt.Errorf("send telegram message: %w", err)
	}

	return nil
}

func escapeMarkdown(text string) string {
	replacer := strings.NewReplacer(
		"_", "\\_",
		"*", "\\*",
		"[", "\\[",
		"]", "\\]",
		"`", "\\`",
	)
	return replacer.Replace(text)
}
