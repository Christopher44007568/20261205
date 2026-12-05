package store

// Entry is one local UI string offered to the pseudo-localization preview.
// The same catalog shape is mirrored by web/js/seed.js for offline fallback.
type Entry struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Source    string `json:"source"`
	Context   string `json:"context"`
	Control   string `json:"control"`
	Placement string `json:"placement"`
}

// SeedCatalog returns the built-in Chinese UI strings. Each string exercises
// at least one protection category (variables, links or shortcuts) or serves
// as a layout/truncation probe.
func SeedCatalog() []Entry {
	return []Entry{
		{ID: "new", Key: "file.new", Source: "新建文档", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "open", Key: "file.open", Source: "打开文件（Ctrl+O）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "save", Key: "file.save", Source: "保存（Ctrl+S）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "save_as", Key: "file.saveAs", Source: "另存为…（Ctrl+Shift+S）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "undo", Key: "edit.undo", Source: "撤销（Ctrl+Z）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "redo", Key: "edit.redo", Source: "重做（Ctrl+Y）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "find", Key: "edit.find", Source: "查找（Ctrl+F）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "replace", Key: "edit.replace", Source: "替换（Ctrl+H）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "copy", Key: "edit.copy", Source: "复制（Ctrl+C）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "paste", Key: "edit.paste", Source: "粘贴（Ctrl+V）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "select_all", Key: "edit.selectAll", Source: "全选（Ctrl+A）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "bold", Key: "format.bold", Source: "加粗（Ctrl+B）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "settings", Key: "app.settings", Source: "设置（Ctrl+,）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "copy_mac", Key: "edit.copyMac", Source: "复制（⌘C）", Context: "按钮", Control: "button", Placement: "toolbar"},
		{ID: "command_palette", Key: "app.commandPalette", Source: "命令面板（Ctrl+Shift+P）", Context: "菜单项", Control: "menuitem", Placement: "menu"},
		{ID: "export", Key: "file.export", Source: "导出预览 JSON（Ctrl+E）", Context: "菜单项", Control: "menuitem", Placement: "menu"},
		{ID: "help_link", Key: "help.center", Source: "查看<a href=\"https://example.com/help\">帮助中心</a>了解更多", Context: "链接", Control: "link", Placement: "dialog"},
		{ID: "guide_link", Key: "help.guide", Source: "阅读[伪本地化指南](https://example.com/pseudoloc)获取帮助", Context: "链接", Control: "link", Placement: "catalog"},
		{ID: "status_url", Key: "status.page", Source: "服务状态 https://status.example.com/health", Context: "状态", Control: "status", Placement: "statusbar"},
		{ID: "welcome_var", Key: "welcome.greeting", Source: "欢迎回来，{userName}！你有 {count} 条未读消息。", Context: "提示", Control: "text", Placement: "dialog"},
		{ID: "upload", Key: "upload.progress", Source: "正在上传 {fileName}（{percent}%），请稍候…", Context: "进度", Control: "text", Placement: "dialog"},
		{ID: "delete_confirm", Key: "dialog.delete", Source: "删除项目「{itemName}」？此操作无法撤销，按 Delete 确认。", Context: "对话框", Control: "text", Placement: "dialog"},
		{ID: "tab_preview", Key: "tab.preview", Source: "字符串预览", Context: "标签", Control: "tab", Placement: "tabs"},
		{ID: "tab_layout", Key: "tab.layout", Source: "布局检查", Context: "标签", Control: "tab", Placement: "tabs"},
		{ID: "tab_truncation", Key: "tab.truncation", Source: "截断审计", Context: "标签", Control: "tab", Placement: "tabs"},
		{ID: "tab_versions", Key: "tab.versions", Source: "版本比较", Context: "标签", Control: "tab", Placement: "tabs"},
		{ID: "nav_strings", Key: "nav.strings", Source: "界面字符串", Context: "导航", Control: "navitem", Placement: "sidebar"},
		{ID: "nav_staging", Key: "nav.staging", Source: "导入暂存", Context: "导航", Control: "navitem", Placement: "sidebar"},
		{ID: "nav_history", Key: "nav.history", Source: "提交历史", Context: "导航", Control: "navitem", Placement: "sidebar"},
		{ID: "field_name", Key: "form.projectName", Source: "项目名称", Context: "表单标签", Control: "label", Placement: "dialog"},
		{ID: "field_owner", Key: "form.owner", Source: "负责人", Context: "表单标签", Control: "label", Placement: "dialog"},
		{ID: "btn_cancel", Key: "dialog.cancel", Source: "取消", Context: "按钮", Control: "button", Placement: "dialog"},
		{ID: "btn_delete", Key: "dialog.confirmDelete", Source: "确认删除", Context: "危险按钮", Control: "button", Placement: "dialog"},
		{ID: "long_notice", Key: "notice.pseudo", Source: "伪本地化预览会把界面字符串按所选膨胀比例确定性地拉长，用来提前发现按钮、菜单、标签页和对话框中被截断或换行异常的控件；所有变量、链接地址与键盘快捷键都保持原样。", Context: "说明", Control: "paragraph", Placement: "dialog"},
	}
}
