package main

import (
	"webrecorder/store"
)

// SessionInfo 是 list_sessions 工具返回给 LLM 的会话摘要结构。
type SessionInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	StartedAt    string `json:"started_at"`
	EndedAt      string `json:"ended_at"`
	RequestCount int    `json:"request_count"`
}

// ListSessionsArgs 是 list_sessions 工具的入参。
type ListSessionsArgs struct {
	Limit         int  `json:"limit"`
	IncludeActive bool `json:"include_active"`
}

// ListSessions 是 list_sessions 工具的处理函数（纯函数，不依赖 MCP 框架，可独立测）。
// limit<=0 或 >100 时 clamp 到 50（与 store 默认一致）。
func ListSessions(st *store.Store, args ListSessionsArgs) ([]SessionInfo, error) {
	limit := args.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	sessions, err := st.ListSessions(limit, args.IncludeActive)
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, SessionInfo{
			ID:           s.ID,
			Name:         s.Name,
			StartedAt:    s.StartedAt,
			EndedAt:      s.EndedAt,
			RequestCount: s.RequestCount,
		})
	}
	return out, nil
}
