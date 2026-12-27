package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

const defaultPortfolioURL = "https://muharferdiansyah.my.id"

// BotLinkService defines the link & analytics operations exposed to Telegram commands.
type BotLinkService interface {
	CreateLink(ctx context.Context, in domain.CreateLinkInput) (*domain.Link, error)
	ListLinks(ctx context.Context) ([]domain.Link, error)
	DeleteLink(ctx context.Context, slug string) error
	GetAnalytics(ctx context.Context, days int) (*domain.AnalyticsSummary, error)
}

// TelegramBot polls Telegram updates and executes admin commands strictly from allowedChatID.
type TelegramBot struct {
	botToken      string
	allowedChatID string
	baseDomain    string
	linkSvc       BotLinkService
	notifier      Notifier
	httpClient    *http.Client
	apiBaseURL    string
	logger        *slog.Logger
}

// NewTelegramBot creates a long-polling Telegram command bot locked to a single chat ID.
func NewTelegramBot(
	botToken, allowedChatID, baseDomain string,
	linkSvc BotLinkService,
	replyNotifier Notifier,
	logger *slog.Logger,
) *TelegramBot {
	return &TelegramBot{
		botToken:      botToken,
		allowedChatID: strings.TrimSpace(allowedChatID),
		baseDomain:    strings.TrimRight(baseDomain, "/"),
		linkSvc:       linkSvc,
		notifier:      replyNotifier,
		httpClient:    &http.Client{Timeout: 40 * time.Second},
		apiBaseURL:    "https://api.telegram.org",
		logger:        logger,
	}
}

type tgUpdatesResponse struct {
	OK     bool       `json:"ok"`
	Result []tgUpdate `json:"result"`
}

type tgUpdate struct {
	UpdateID int64      `json:"update_id"`
	Message  *tgMessage `json:"message"`
}

type tgMessage struct {
	Chat tgChat `json:"chat"`
	Text string `json:"text"`
}

type tgChat struct {
	ID int64 `json:"id"`
}

// Run starts long-polling Telegram until ctx is canceled.
func (b *TelegramBot) Run(ctx context.Context) {
	b.logger.Info("telegram command bot started")
	var offset int64

	for {
		select {
		case <-ctx.Done():
			b.logger.Info("telegram command bot stopped")
			return
		default:
		}

		updates, err := b.getUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				b.logger.Info("telegram command bot stopped")
				return
			}
			b.logger.Warn("telegram getUpdates failed, retrying", slog.String("error", strings.ReplaceAll(err.Error(), b.botToken, "[REDACTED]")))
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			continue
		}

		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message == nil {
				continue
			}
			b.handleMessage(ctx, strconv.FormatInt(u.Message.Chat.ID, 10), u.Message.Text)
		}
	}
}

func (b *TelegramBot) getUpdates(ctx context.Context, offset int64) ([]tgUpdate, error) {
	endpoint := fmt.Sprintf("%s/bot%s/getUpdates?timeout=30&offset=%d", b.apiBaseURL, b.botToken, offset)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram getUpdates returned status %d", resp.StatusCode)
	}

	var parsed tgUpdatesResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if !parsed.OK {
		return nil, fmt.Errorf("telegram getUpdates ok=false")
	}
	return parsed.Result, nil
}

// handleMessage validates sender chat ID and dispatches supported slash commands.
func (b *TelegramBot) handleMessage(ctx context.Context, chatID, text string) {
	// Strict owner-only check: silently ignore messages from any other chat.
	if chatID != b.allowedChatID {
		return
	}

	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return
	}

	fields := strings.Fields(text)
	cmd := strings.ToLower(strings.Split(fields[0], "@")[0])
	args := fields[1:]

	var reply string
	switch cmd {
	case "/start", "/help":
		reply = b.helpText()
	case "/newlink":
		reply = b.cmdNewLink(ctx, args)
	case "/links":
		reply = b.cmdListLinks(ctx)
	case "/del":
		reply = b.cmdDeleteLink(ctx, args)
	case "/stats":
		reply = b.cmdStats(ctx, args)
	case "/digest":
		reply = b.cmdDigest(ctx)
	default:
		reply = "Unknown command. Send /help to see available commands."
	}

	sendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := b.notifier.Send(sendCtx, reply); err != nil {
		b.logger.Warn("failed to send telegram bot reply", slog.String("error", err.Error()))
	}
}

func (b *TelegramBot) helpText() string {
	return "<b>Portfolio Hub Bot Commands</b>\n\n" +
		"<code>/newlink &lt;slug&gt; &lt;url|porto&gt; [label...]</code>\n" +
		"Create a tracked short link.\n" +
		"Example: <code>/newlink goto porto PT GoTo - Backend</code>\n\n" +
		"<code>/links</code> — List all short links\n" +
		"<code>/del &lt;slug&gt;</code> — Delete a short link\n" +
		"<code>/stats [days]</code> — Analytics summary (default 30d)\n" +
		"<code>/digest</code> — Preview weekly digest now\n" +
		"<code>/help</code> — Show this help"
}

func (b *TelegramBot) cmdNewLink(ctx context.Context, args []string) string {
	if len(args) < 2 {
		return "Usage: <code>/newlink &lt;slug&gt; &lt;url|porto&gt; [label...]</code>\nExample: <code>/newlink goto porto PT GoTo</code>"
	}

	slug := strings.ToLower(strings.TrimSpace(args[0]))
	targetURL := strings.TrimSpace(args[1])
	if strings.EqualFold(targetURL, "porto") || targetURL == "-" {
		targetURL = defaultPortfolioURL
	}

	label := ""
	if len(args) > 2 {
		label = strings.Join(args[2:], " ")
	}

	link, err := b.linkSvc.CreateLink(ctx, domain.CreateLinkInput{
		Slug:      slug,
		TargetURL: targetURL,
		Label:     label,
		Notes:     "Created via Telegram bot",
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrSlugAlreadyExists):
			return fmt.Sprintf("Slug <code>/%s</code> already exists.", EscapeHTML(slug))
		case errors.Is(err, domain.ErrInvalidInput):
			return fmt.Sprintf("Invalid input: %s", EscapeHTML(err.Error()))
		default:
			return "Failed to create link. Please check server logs."
		}
	}

	shortURL := fmt.Sprintf("%s/%s", b.baseDomain, link.Slug)
	lbl := link.Label
	if lbl == "" {
		lbl = "-"
	}
	return fmt.Sprintf(
		"<b>Short Link Created!</b>\nURL: <code>%s</code>\nTarget: %s\nLabel: %s",
		EscapeHTML(shortURL),
		EscapeHTML(link.TargetURL),
		EscapeHTML(lbl),
	)
}

func (b *TelegramBot) cmdListLinks(ctx context.Context) string {
	links, err := b.linkSvc.ListLinks(ctx)
	if err != nil {
		return "Failed to fetch links."
	}
	if len(links) == 0 {
		return "No short links yet. Use <code>/newlink</code> to create one."
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("<b>Short Links (%d)</b>\n", len(links)))
	limit := len(links)
	if limit > 20 {
		limit = 20
	}
	for i := 0; i < limit; i++ {
		l := links[i]
		lbl := l.Label
		if lbl == "" {
			lbl = l.TargetURL
		}
		sb.WriteString(fmt.Sprintf("• <code>/%s</code> — %s\n", EscapeHTML(l.Slug), EscapeHTML(lbl)))
	}
	if len(links) > limit {
		sb.WriteString(fmt.Sprintf("\n<i>...and %d more</i>", len(links)-limit))
	}
	return sb.String()
}

func (b *TelegramBot) cmdDeleteLink(ctx context.Context, args []string) string {
	if len(args) != 1 {
		return "Usage: <code>/del &lt;slug&gt;</code>"
	}
	slug := strings.ToLower(strings.TrimSpace(args[0]))
	if err := b.linkSvc.DeleteLink(ctx, slug); err != nil {
		if errors.Is(err, domain.ErrLinkNotFound) {
			return fmt.Sprintf("Slug <code>/%s</code> not found.", EscapeHTML(slug))
		}
		return "Failed to delete link."
	}
	return fmt.Sprintf("Deleted <code>/%s</code> and cleared cache.", EscapeHTML(slug))
}

func (b *TelegramBot) cmdStats(ctx context.Context, args []string) string {
	days := 30
	if len(args) >= 1 {
		parsed, err := strconv.Atoi(args[0])
		if err != nil || parsed <= 0 {
			return "Usage: <code>/stats [days]</code> (example: <code>/stats 7</code>)"
		}
		days = parsed
	}

	summary, err := b.linkSvc.GetAnalytics(ctx, days)
	if err != nil {
		return "Failed to fetch analytics."
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("<b>Analytics (Last %d Days)</b>\n", summary.PeriodDays))
	sb.WriteString(fmt.Sprintf("Total Clicks: <b>%d</b> (Unique: %d)\n", summary.TotalClicks, summary.UniqueVisitors))
	sb.WriteString(fmt.Sprintf("CV Downloads: <b>%d</b>\n", summary.TotalCVDownload))
	sb.WriteString(fmt.Sprintf("Contact Messages: <b>%d</b>\n", summary.TotalContacts))

	if len(summary.Links) > 0 {
		sb.WriteString("\n<b>Top Links:</b>\n")
		top := len(summary.Links)
		if top > 8 {
			top = 8
		}
		for i := 0; i < top; i++ {
			l := summary.Links[i]
			sb.WriteString(fmt.Sprintf("• <code>/%s</code>: %d clicks (%d unique)\n",
				EscapeHTML(l.Slug), l.TotalClicks, l.UniqueVisitors))
		}
	}
	return sb.String()
}

func (b *TelegramBot) cmdDigest(ctx context.Context) string {
	summary, err := b.linkSvc.GetAnalytics(ctx, 7)
	if err != nil {
		return "Failed to generate weekly digest."
	}
	return FormatWeeklyDigest(summary)
}
