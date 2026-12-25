package locales

func init() {
	// Scan dialog.
	add("Scan your agents", "扫描你的 Agent")
	add("Sources", "来源")
	add("First run", "首次运行")
	add("ctx-box reads local session files to build a searchable archive of questions and operations. It never uploads anything.", "ctx-box 读取本地会话文件，构建可搜索的问题与操作归档。它绝不会上传任何内容。")
	add("Close", "关闭")
	add("Looking for known agent stores…", "正在查找已知的 Agent 数据存储…")
	add("No supported agent stores were found. Sessions appear here once an agent has written one on this machine.", "未找到受支持的 Agent 数据存储。当 Agent 在本机写入会话后，会话会显示在这里。")
	add("agent", "个 Agent")
	add("agents", "个 Agent")
	add("%d %s, %s, %s", "%d %s，%s，%s")
	add("%d session", "%d 个会话")
	add("%d sessions", "%d 个会话")
	add("Indexing sessions", "正在索引会话")
	add("Finishing…", "即将完成…")
	add("You can change sources later.", "稍后可以更改来源。")
	add("Cancel", "取消")
	add("Scan & build archive", "扫描并构建归档")
	add("Rescan selected", "重新扫描所选")
	add("Indexing %d%%", "正在索引 %d%%")
	add("Not found", "未找到")

	// Search results panel.
	add("Prompt search results", "提示词搜索结果")
	add("RECENT", "最近")
	add("MATCHES", "匹配")
	add("No sessions indexed yet.", "尚未索引任何会话。")
	add("Scan your agents to build the archive.", "扫描你的 Agent 以构建归档。")
	add("Keep typing…", "继续输入…")
	add("Two characters search every prompt in the archive.", "输入两个字符即可搜索归档中的全部提示词。")
	add("No prompts match “%s”.", "没有与“%s”匹配的提示词。")
	add("Try a shorter phrase or the session title.", "试试更短的短语或会话标题。")
	add("opens the first match", "打开第一个匹配项")
	add("esc closes", "esc 关闭")
	add("Untitled session", "未命名会话")

	// Auth preview modal.
	add("Auth file preview", "认证文件预览")
	add("AUTH FILE", "认证文件")
	add("No local file", "没有本地文件")
	add("Secrets are masked here.", "此处密钥已遮盖。")
	add("Open raw file", "打开原始文件")
	add("The raw file may contain live tokens; it opens outside ctx-box.", "原始文件可能包含有效 Token；它会在 ctx-box 之外打开。")
}
