package main

import (
	"fmt"
	"github.com/Julian901/dscli-marulin/internal/lp"
	"github.com/spf13/cobra"
	"os"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "demo", Hidden: true, Run: func(*cobra.Command, []string) {
		banner(os.Stdout)
		fmt.Println("❯ /resume")
		chats := []lp.ConversationInfo{{ID: "demo-1", Title: "Портфолио — обновление проекта", URL: "demo-1"}, {ID: "demo-2", Title: "Лендинг студии", URL: "demo-2"}, {ID: "demo-3", Title: "Анализ данных", URL: "demo-3"}}
		_, _ = chooseConversation(chats, func(prompt string) (string, error) { fmt.Println(prompt + "2"); return "2", nil }, os.Stdout)
		showPreview(os.Stdout, lp.ConversationInfo{Title: "Лендинг студии", Messages: []lp.ChatMessage{{Role: "user", Text: "Добавь форму обратной связи и проверь мобильную версию."}, {Role: "assistant", Text: "Форма добавлена. Проверка мобильной версии прошла."}}})
		fmt.Println("❯ [Image 1] Сделай кнопку как на изображении")
	}})
}
