package app_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/imabg/authx/internal/app"
	"github.com/imabg/authx/internal/app/mock"
	"github.com/imabg/authx/internal/hasher"
	"github.com/imabg/authx/internal/mail"
	"github.com/imabg/authx/internal/secret"
	"go.uber.org/mock/gomock"
	"uuid"
)

type fakeSMTPRepo struct {
	mu    sync.Mutex
	byApp map[uuid.UUID][]app.SMTPConfig
}

func newFakeSMTPRepo() *fakeSMTPRepo {
	return &fakeSMTPRepo{byApp: map[uuid.UUID][]app.SMTPConfig{}}
}

func (f *fakeSMTPRepo) Create(_ context.Context, cfg app.SMTPConfig) (app.SMTPConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cfg.ID = uuid.New()
	cfg.Active = false
	f.byApp[cfg.ApplicationID] = append(f.byApp[cfg.ApplicationID], cfg)
	return cfg, nil
}

func (f *fakeSMTPRepo) ListByApplication(_ context.Context, applicationID uuid.UUID) ([]app.SMTPConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]app.SMTPConfig(nil), f.byApp[applicationID]...)
	return out, nil
}

func (f *fakeSMTPRepo) GetByID(_ context.Context, applicationID, id uuid.UUID) (app.SMTPConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, cfg := range f.byApp[applicationID] {
		if cfg.ID == id {
			return cfg, nil
		}
	}
	return app.SMTPConfig{}, app.ErrSMTPNotFound
}

func (f *fakeSMTPRepo) GetActive(_ context.Context, applicationID uuid.UUID) (app.SMTPConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, cfg := range f.byApp[applicationID] {
		if cfg.Active {
			return cfg, nil
		}
	}
	return app.SMTPConfig{}, app.ErrSMTPNotFound
}

func (f *fakeSMTPRepo) Update(_ context.Context, cfg app.SMTPConfig) (app.SMTPConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.byApp[cfg.ApplicationID]
	for i, existing := range list {
		if existing.ID == cfg.ID {
			list[i] = cfg
			f.byApp[cfg.ApplicationID] = list
			return cfg, nil
		}
	}
	return app.SMTPConfig{}, app.ErrSMTPNotFound
}

func (f *fakeSMTPRepo) Activate(_ context.Context, applicationID, id uuid.UUID) (app.SMTPConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.byApp[applicationID]
	found := false
	var activated app.SMTPConfig
	for i := range list {
		list[i].Active = list[i].ID == id
		if list[i].ID == id {
			found = true
			activated = list[i]
		}
	}
	if !found {
		return app.SMTPConfig{}, app.ErrSMTPNotFound
	}
	f.byApp[applicationID] = list
	return activated, nil
}

func (f *fakeSMTPRepo) Delete(_ context.Context, applicationID, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.byApp[applicationID]
	out := list[:0]
	found := false
	for _, cfg := range list {
		if cfg.ID == id {
			found = true
			continue
		}
		out = append(out, cfg)
	}
	if !found {
		return app.ErrSMTPNotFound
	}
	f.byApp[applicationID] = out
	return nil
}

func TestSMTPStoreLifecycle(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mock.NewMockAppRepository(ctrl)
	smtpRepo := newFakeSMTPRepo()
	box, err := secret.NewBox("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}
	appID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	repo.EXPECT().GetByID(gomock.Any(), appID).Return(app.Application{ID: appID, Settings: app.DefaultSettings()}, nil).AnyTimes()

	store := app.NewSMTPStore(repo, smtpRepo, box)
	ctx := t.Context()

	first, err := store.Create(ctx, appID, app.SMTPCreateInput{
		Name:     "primary",
		Host:     "smtp.example.com",
		Port:     587,
		Username: "acme",
		Password: "czNjcmV0",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if first.Active {
		t.Fatal("new configs must default to inactive")
	}
	if first.Username != "" || first.Password != "" {
		t.Fatalf("create leaked credentials: %+v", first)
	}

	second, err := store.Create(ctx, appID, app.SMTPCreateInput{
		Name: "backup",
		Host: "smtp-backup.example.com",
		Port: 465,
	})
	if err != nil {
		t.Fatalf("Create backup: %v", err)
	}

	activated, err := store.Activate(ctx, appID, first.ID)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if !activated.Active {
		t.Fatal("expected active")
	}

	listed, err := store.List(ctx, appID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("len = %d", len(listed))
	}
	activeCount := 0
	for _, cfg := range listed {
		if cfg.Username != "" || cfg.Password != "" {
			t.Fatalf("list leaked credentials: %+v", cfg)
		}
		if cfg.Active {
			activeCount++
			if cfg.ID != first.ID {
				t.Fatalf("active id = %s", cfg.ID)
			}
		}
	}
	if activeCount != 1 {
		t.Fatalf("activeCount = %d", activeCount)
	}

	activated, err = store.Activate(ctx, appID, second.ID)
	if err != nil {
		t.Fatalf("Activate second: %v", err)
	}
	if !activated.Active || activated.ID != second.ID {
		t.Fatalf("activated = %+v", activated)
	}
	listed, _ = store.List(ctx, appID)
	activeCount = 0
	for _, cfg := range listed {
		if cfg.Active {
			activeCount++
			if cfg.ID != second.ID {
				t.Fatalf("active id = %s want %s", cfg.ID, second.ID)
			}
		}
	}
	if activeCount != 1 {
		t.Fatalf("activeCount after switch = %d", activeCount)
	}

	_, err = store.Create(ctx, appID, app.SMTPCreateInput{Host: "smtp.example.com", Port: 587, Password: "not-base64!"})
	if err == nil || !strings.Contains(err.Error(), "mail.smtp.password must be base64-encoded") {
		t.Fatalf("error = %v", err)
	}
}

func TestGetByClientCredentialsUsesActiveSMTP(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mock.NewMockAppRepository(ctrl)
	smtpRepo := newFakeSMTPRepo()
	box, err := secret.NewBox("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}
	appID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	settings := app.DefaultSettings()
	settings.Mail.Provider = mail.ProviderSMTP
	settings.Mail.FromEmail = "noreply@example.com"
	hash, err := hasher.Hash("s3cret")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	stored := app.Application{
		ID:               appID,
		ClientID:         "app_demo",
		ClientSecretHash: hash,
		Settings:         settings,
		Status:           app.StatusActive,
	}
	repo.EXPECT().GetByClientID(gomock.Any(), "app_demo").Return(stored, nil)
	repo.EXPECT().GetByID(gomock.Any(), appID).Return(stored, nil).AnyTimes()

	store := app.NewSMTPStore(repo, smtpRepo, box)
	svc := app.NewServiceWithDeps(repo, store, box)
	ctx := t.Context()
	created, err := store.Create(ctx, appID, app.SMTPCreateInput{
		Host:     "smtp.example.com",
		Port:     587,
		Username: "acme",
		Password: "czNjcmV0",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := store.Activate(ctx, appID, created.ID); err != nil {
		t.Fatalf("activate: %v", err)
	}

	got, err := svc.GetByClientCredentials(ctx, "app_demo", "s3cret")
	if err != nil {
		t.Fatalf("GetByClientCredentials: %v", err)
	}
	if got.Settings.Mail.SMTP.Host != "smtp.example.com" || got.Settings.Mail.SMTP.Username != "acme" || got.Settings.Mail.SMTP.Password != "s3cret" {
		t.Fatalf("hydrated smtp = %+v", got.Settings.Mail.SMTP)
	}
}

func TestSMTPStoreSeedFromSettings(t *testing.T) {
	appID := uuid.MustParse("eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee")
	newStore := func(t *testing.T) (*app.SMTPStore, *fakeSMTPRepo) {
		t.Helper()
		ctrl := gomock.NewController(t)
		smtpRepo := newFakeSMTPRepo()
		return app.NewSMTPStore(mock.NewMockAppRepository(ctrl), smtpRepo, secret.Disabled()), smtpRepo
	}

	t.Run("persists inactive default config with trimmed host", func(t *testing.T) {
		store, smtpRepo := newStore(t)
		err := store.SeedFromSettings(t.Context(), appID, mail.Config{SMTP: mail.SMTPConfig{
			Host: " smtp.example.com ", Port: 2525, Username: "user", Password: "pass", TLS: true, SkipVerify: true,
		}})
		if err != nil {
			t.Fatalf("SeedFromSettings: %v", err)
		}
		cfgs, _ := smtpRepo.ListByApplication(t.Context(), appID)
		if len(cfgs) != 1 {
			t.Fatalf("configs = %d, want 1", len(cfgs))
		}
		got := cfgs[0]
		if got.Name != "default" || got.Host != "smtp.example.com" || got.Port != 2525 || got.Username != "user" || got.Password != "pass" || !got.TLS || !got.SkipVerify || got.Active || got.UpdatedBy != "admin" {
			t.Fatalf("seeded = %+v", got)
		}
	})

	t.Run("defaults port to 587 when unset", func(t *testing.T) {
		store, smtpRepo := newStore(t)
		if err := store.SeedFromSettings(t.Context(), appID, mail.Config{SMTP: mail.SMTPConfig{Host: "smtp.example.com"}}); err != nil {
			t.Fatalf("SeedFromSettings: %v", err)
		}
		cfgs, _ := smtpRepo.ListByApplication(t.Context(), appID)
		if len(cfgs) != 1 || cfgs[0].Port != 587 {
			t.Fatalf("configs = %+v", cfgs)
		}
	})

	t.Run("skips empty or blank host", func(t *testing.T) {
		store, smtpRepo := newStore(t)
		for _, host := range []string{"", "   "} {
			if err := store.SeedFromSettings(t.Context(), appID, mail.Config{SMTP: mail.SMTPConfig{Host: host, Port: 587}}); err != nil {
				t.Fatalf("SeedFromSettings(%q): %v", host, err)
			}
		}
		cfgs, _ := smtpRepo.ListByApplication(t.Context(), appID)
		if len(cfgs) != 0 {
			t.Fatalf("configs = %+v, want none", cfgs)
		}
	})

	t.Run("no-op when repo is unset", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		store := app.NewSMTPStore(mock.NewMockAppRepository(ctrl), nil, secret.Disabled())
		if err := store.SeedFromSettings(t.Context(), appID, mail.Config{SMTP: mail.SMTPConfig{Host: "smtp.example.com"}}); err != nil {
			t.Fatalf("SeedFromSettings: %v", err)
		}
	})

	t.Run("no-op on nil store", func(t *testing.T) {
		var store *app.SMTPStore
		if err := store.SeedFromSettings(t.Context(), appID, mail.Config{SMTP: mail.SMTPConfig{Host: "smtp.example.com"}}); err != nil {
			t.Fatalf("SeedFromSettings: %v", err)
		}
	})
}

func TestSMTPStoreEncryptsCredentials(t *testing.T) {
	appID := uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff")
	newStore := func(t *testing.T, box secret.Box) (*app.SMTPStore, *fakeSMTPRepo) {
		t.Helper()
		ctrl := gomock.NewController(t)
		repo := mock.NewMockAppRepository(ctrl)
		repo.EXPECT().GetByID(gomock.Any(), appID).Return(app.Application{ID: appID, Settings: app.DefaultSettings()}, nil).AnyTimes()
		smtpRepo := newFakeSMTPRepo()
		return app.NewSMTPStore(repo, smtpRepo, box), smtpRepo
	}

	t.Run("create stores ciphertext", func(t *testing.T) {
		box, err := secret.NewBox("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
		if err != nil {
			t.Fatalf("NewBox: %v", err)
		}
		store, smtpRepo := newStore(t, box)
		if _, err := store.Create(t.Context(), appID, app.SMTPCreateInput{Host: "smtp.example.com", Port: 587, Username: "acme", Password: "czNjcmV0"}); err != nil {
			t.Fatalf("Create: %v", err)
		}
		cfgs, _ := smtpRepo.ListByApplication(t.Context(), appID)
		if len(cfgs) != 1 {
			t.Fatalf("configs = %d", len(cfgs))
		}
		if !secret.IsEncrypted(cfgs[0].Username) || !secret.IsEncrypted(cfgs[0].Password) {
			t.Fatalf("credentials stored in plaintext: %q / %q", cfgs[0].Username, cfgs[0].Password)
		}
		if user, err := box.Decrypt(cfgs[0].Username); err != nil || user != "acme" {
			t.Fatalf("username = %q, %v", user, err)
		}
		if pass, err := box.Decrypt(cfgs[0].Password); err != nil || pass != "s3cret" {
			t.Fatalf("password = %q, %v", pass, err)
		}
	})

	t.Run("update stores ciphertext", func(t *testing.T) {
		box, err := secret.NewBox("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
		if err != nil {
			t.Fatalf("NewBox: %v", err)
		}
		store, smtpRepo := newStore(t, box)
		created, err := store.Create(t.Context(), appID, app.SMTPCreateInput{Host: "smtp.example.com", Port: 587})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		user, pass := "new-user", "bmV3LXBhc3M="
		updated, err := store.Update(t.Context(), appID, created.ID, app.SMTPUpdateInput{Username: &user, Password: &pass})
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		if updated.ID != created.ID || updated.Host != "smtp.example.com" || updated.Username != "" || updated.Password != "" {
			t.Fatalf("updated = %+v, want redacted config for %s", updated, created.ID)
		}
		stored, err := smtpRepo.GetByID(t.Context(), appID, created.ID)
		if err != nil {
			t.Fatalf("GetByID: %v", err)
		}
		if !secret.IsEncrypted(stored.Username) || !secret.IsEncrypted(stored.Password) {
			t.Fatalf("credentials stored in plaintext: %q / %q", stored.Username, stored.Password)
		}
		if got, err := box.Decrypt(stored.Password); err != nil || got != "new-pass" {
			t.Fatalf("password = %q, %v", got, err)
		}
	})

	t.Run("create surfaces encryption failure", func(t *testing.T) {
		store, smtpRepo := newStore(t, secret.Disabled())
		_, err := store.Create(t.Context(), appID, app.SMTPCreateInput{Host: "smtp.example.com", Port: 587, Username: "acme"})
		if err == nil || err.Error() != "encryption.key is not configured" {
			t.Fatalf("error = %v", err)
		}
		if cfgs, _ := smtpRepo.ListByApplication(t.Context(), appID); len(cfgs) != 0 {
			t.Fatalf("config persisted despite encryption failure: %+v", cfgs)
		}
	})
}

type failingUpdateSMTPRepo struct {
	*fakeSMTPRepo
	err error
}

func (f failingUpdateSMTPRepo) Update(context.Context, app.SMTPConfig) (app.SMTPConfig, error) {
	return app.SMTPConfig{}, f.err
}

func TestSMTPStoreUpdateSurfacesRepositoryError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mock.NewMockAppRepository(ctrl)
	appID := uuid.MustParse("99999999-9999-9999-9999-999999999999")
	repo.EXPECT().GetByID(gomock.Any(), appID).Return(app.Application{ID: appID, Settings: app.DefaultSettings()}, nil).AnyTimes()
	smtpRepo := newFakeSMTPRepo()
	created, err := smtpRepo.Create(t.Context(), app.SMTPConfig{ApplicationID: appID, Host: "smtp.example.com", Port: 587})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	wantErr := errors.New("db down")
	store := app.NewSMTPStore(repo, failingUpdateSMTPRepo{fakeSMTPRepo: smtpRepo, err: wantErr}, secret.Disabled())

	host := "smtp2.example.com"
	got, err := store.Update(t.Context(), appID, created.ID, app.SMTPUpdateInput{Host: &host})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if got.Host != "" {
		t.Fatalf("returned config on error: %+v", got)
	}
}
