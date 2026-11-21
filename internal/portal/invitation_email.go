package portal

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"
)

// queueInvitation uses the owner's existing workspace sender and targeted account address.
func (e *EmailService) queueInvitation(ctx context.Context, ws string, inviter User, recipient, token string) (string, string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c, err := e.load(ctx, ws)
	if err != nil {
		return "", "", errors.New("Email settings unavailable; share the private invitation link instead")
	}
	if err = validateEmail(&c.EmailConfig); err != nil {
		return "", "", errors.New("Save your work email and workspace names in Settings before emailing invitations")
	}
	if !e.managed && c.Username != "" && c.Cipher == "" {
		return "", "", errors.New("Configure the workspace's SMTP credential first")
	}
	details, err := e.server.Store.Invitation(ctx, token)
	if err != nil {
		return "", "", err
	}
	address, err := email(recipient)
	if err != nil || address != details.Email {
		return "", "", ErrDenied
	}
	link := c.BaseURL + "/?invite=" + url.QueryEscape(token)
	text := fmt.Sprintf("%s has invited you to the Sentinel workspace %q.\n\nIntended account: %s\nOffered access: Investigator\nExpires: %s\n\nAccept invitation: %s\n\nSign in using the intended account, or create that account using this invitation. Accepting adds this workspace alongside your own My network workspace. You can review evidence, add attributed comments and record review outcomes; this invitation does not grant owner controls or start capture on your device.\n\nThis private link is single-use and can be revoked by the workspace owner. Do not forward it. An invitation does not bypass network reachability: use the configured LAN/VPN connection to reach the portal. Reply manually to this email to contact the manager.", inviter.Name, details.WorkspaceName, details.Email, details.Expires.UTC().Format(time.RFC3339), link)
	id, err := e.queue(ctx, ws, c, "invitation", "", "invite:"+hash(token), "Sentinel workspace invitation - "+details.WorkspaceName, text, []string{address}, nil)
	return id, link, err
}
