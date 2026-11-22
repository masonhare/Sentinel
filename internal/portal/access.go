package portal

import (
	"context"
)

type AccessEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Role    string `json:"role"`
	Expires int64  `json:"expires,omitempty"`
}
type WorkspaceAccess struct {
	Members     []AccessEntry `json:"members"`
	Invitations []AccessEntry `json:"invitations"`
}

func (s *Store) Access(ctx context.Context, ws string) (WorkspaceAccess, error) {
	value := WorkspaceAccess{Members: []AccessEntry{}, Invitations: []AccessEntry{}}
	rows, err := s.db.QueryContext(ctx, `SELECT u.id,u.name,u.email,m.role FROM portal_members m JOIN portal_users u ON u.id=m.user_id WHERE m.workspace=? ORDER BY m.role DESC,u.name`, ws)
	if err != nil {
		return value, err
	}
	for rows.Next() {
		var v AccessEntry
		if err = rows.Scan(&v.ID, &v.Name, &v.Email, &v.Role); err != nil {
			rows.Close()
			return value, err
		}
		value.Members = append(value.Members, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return value, err
	}
	rows, err = s.db.QueryContext(ctx, `SELECT token,email,expires FROM portal_invites WHERE workspace=? AND used=0 AND expires>? ORDER BY expires DESC`, ws, s.now().Unix())
	if err != nil {
		return value, err
	}
	defer rows.Close()
	for rows.Next() {
		var v AccessEntry
		if err = rows.Scan(&v.ID, &v.Email, &v.Expires); err != nil {
			return value, err
		}
		v.Role = "investigator"
		value.Invitations = append(value.Invitations, v)
	}
	return value, rows.Err()
}
