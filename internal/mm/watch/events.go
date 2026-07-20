package watch

// event is one line-delimited JSON object emitted to stdout. Marshaled map keys
// are sorted alphabetically by encoding/json, so output is deterministic.
type event = map[string]any

func startedEvent(rootID, permalink string, intervalSec, baselineReplyCount int, ignoreAuthor string) event {
	return event{
		"type":                 "started",
		"root_id":              rootID,
		"permalink":            permalink,
		"interval_sec":         intervalSec,
		"baseline_reply_count": baselineReplyCount,
		"ignoring_author":      ignoreAuthor,
	}
}

func historyEvent(rootID, postID, author string, createAt int64, message string, isRoot bool) event {
	return event{
		"type":      "history",
		"root_id":   rootID,
		"post_id":   postID,
		"author":    author,
		"create_at": createAt,
		"message":   message,
		"is_root":   isRoot,
	}
}

func newReplyEvent(rootID, postID, author string, createAt int64, message, permalink string) event {
	return event{
		"type":      "new_reply",
		"root_id":   rootID,
		"post_id":   postID,
		"author":    author,
		"create_at": createAt,
		"message":   message,
		"permalink": permalink,
	}
}

func channelStartedEvent(channelID, channelName string, intervalSec, historyCount int, ignoreAuthor string) event {
	return event{
		"type":            "started",
		"channel_id":      channelID,
		"channel":         channelName,
		"interval_sec":    intervalSec,
		"history_count":   historyCount,
		"ignoring_author": ignoreAuthor,
	}
}

func channelHistoryEvent(channelID, postID, author string, createAt int64, message, permalink string) event {
	return event{
		"type":       "history",
		"channel_id": channelID,
		"post_id":    postID,
		"author":     author,
		"create_at":  createAt,
		"message":    message,
		"permalink":  permalink,
	}
}

func newPostEvent(channelID, postID, author string, createAt int64, message, permalink string) event {
	return event{
		"type":       "new_post",
		"channel_id": channelID,
		"post_id":    postID,
		"author":     author,
		"create_at":  createAt,
		"message":    message,
		"permalink":  permalink,
	}
}

func errorEvent(detail string) event {
	return event{"type": "error", "detail": detail}
}

func stoppedEvent(reason string) event {
	return event{"type": "stopped", "reason": reason}
}
