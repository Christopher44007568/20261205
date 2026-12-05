package lab

func seedStrings() map[string]map[string]string {
	return mergeLocales(
		map[string]map[string]string{
			"zh-CN": {
				"account.title":         "账户设置与安全中心",
				"account.subtitle":      "管理你的个人资料、订阅方案和访问权限",
				"account.plan":          "专业版",
				"account.owner":         "账户持有人",
				"account.owner_value":   "陈晓明",
				"account.region":        "数据区域",
				"account.region_value":  "亚太 · 上海",
				"account.billing":       "账单周期",
				"account.billing_value": "每月 18 日",
				"account.close":         "注销账户",
				"action.save":           "保存更改",
				"action.cancel":         "取消",
				"action.publish":        "立即发布",
				"action.preview":        "预览",
				"action.help":           "查看帮助",
				"composer.title":        "发布新的项目更新",
				"composer.hint":         "检查内容后即可发布给关注者。",
				"shortcut.submit":       "⌘ + ↵ 提交",
				"media.title":           "季度回顾视频",
				"media.message":         "一段三分十二秒的产品更新录像。",
				"media.play":            "播放视频",
				"status.sync":           "正在同步最新状态",
				"status.title":          "所有系统运行正常",
				"status.detail":         "最近一次检查发生在两分钟前，消息队列与同步服务均可用。",
				"policy.title":          "服务条款更新说明",
				"policy.body":           "我们更新了数据保留与账户导出条款。新的说明明确了备份保存周期、删除请求的处理时限，以及管理员导出审计记录时需要遵循的权限范围。请在使用协作功能前确认这些变化。",
				"policy.ack":            "我已阅读并继续",
			},
			"en": {
				"account.title":         "Account Settings and Security Center",
				"account.subtitle":      "Manage your profile, subscription plan, and access permissions",
				"account.plan":          "Professional",
				"account.owner":         "Account owner",
				"account.owner_value":   "Chen Xiaoming",
				"account.region":        "Data region",
				"account.region_value":  "Asia Pacific · Shanghai",
				"account.billing":       "Billing cycle",
				"account.billing_value": "18th of each month",
				"account.close":         "Close account",
				"action.save":           "Save changes",
				"action.cancel":         "Cancel",
				"action.publish":        "Publish now",
				"action.preview":        "Preview",
				"action.help":           "View help",
				"composer.title":        "Publish a new project update",
				"composer.hint":         "Review the content, then publish it to your followers.",
				"shortcut.submit":       "⌘ + ↵ Submit",
				"media.title":           "Quarterly review video",
				"media.message":         "A three-minute product update recording.",
				"media.play":            "Play video",
				"status.sync":           "Synchronizing status",
				"status.title":          "All systems are operating normally",
				"status.detail":         "The latest check completed two minutes ago. Message queues and sync services are available.",
				"policy.title":          "Terms of service update",
				"policy.body":           "We updated the data retention and account export terms. The new notice clarifies backup retention periods, the handling deadline for deletion requests, and the permissions administrators need when exporting audit records. Please confirm these changes before using collaboration features.",
				"policy.ack":            "I have read this and want to continue",
			},
		},
		stringsDE(),
		stringsJA(),
		stringsRU(),
	)
}

func mergeLocales(parts ...map[string]map[string]string) map[string]map[string]string {
	out := make(map[string]map[string]string)
	for _, part := range parts {
		for locale, values := range part {
			out[locale] = values
		}
	}
	return out
}
