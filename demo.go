package main

import (
	"context"
	"fmt"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "demo", Hidden: true, Run: func(*cobra.Command, []string) {
		m := newChatUI(context.Background())
		defer m.client.Close()
		m.workspace = "~/project"
		m.width = 104
		m.height = 27
		m.viewport.Width = 104
		m.viewport.Height = 18
		m.editor.SetWidth(104)
		m.entries = []uiEntry{
			{role: "Открыт чат", text: "Лендинг студии"},
			{role: "user", text: "Добавь форму обратной связи и проверь мобильную версию."},
			{role: "assistant", text: "Форма добавлена. Проверка мобильной версии прошла.", reasoning: []string{"Проверяю форму и мобильную разметку. Это демонстрационный текст скрытой панели."}},
		}
		m.editor.SetValue("[Image 1] Сделай кнопку как на изображении")
		m.refresh(false)
		fmt.Println(m.View())
	}})
}
