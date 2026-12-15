package app

import (
	"context"
	"fmt"

	"github.com/fyom/fyom/internal/playback"
	"github.com/fyom/fyom/internal/provider"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/pkg/presign"
)

// ResolvePlaybackSource returns the playable source for the embedded
// desktop player: a validated absolute local file path for local
// providers, or a presigned stream URL otherwise. Resolution reuses
// playback.Service, so roots validation and long-lived presigning
// match external-player launches exactly. The returned value never
// leaves the desktop process.
//
// Callers must have already authorized the item for the current user
// (the native detail page is loaded through the permission-filtered
// API, so reachable IDs are authorized by construction).
func (r *DesktopRuntime) ResolvePlaybackSource(ctx context.Context, itemID string) (string, error) {
	if r == nil || r.db == nil {
		return "", fmt.Errorf("desktop runtime not initialized")
	}
	item, err := repository.NewMediaRepository(r.db).Get(ctx, itemID)
	if err != nil {
		return "", err
	}
	if item == nil {
		return "", fmt.Errorf("media item not found: %s", itemID)
	}
	target, err := r.playbackService(ctx).ResolveTarget(ctx, item)
	if err != nil {
		return "", err
	}
	return target.Value, nil
}

// playbackService builds the playback service with a provider
// registry mirroring server.New (local provider plus enabled
// database providers).
func (r *DesktopRuntime) playbackService(ctx context.Context) *playback.Service {
	signer := presign.NewSigner(r.cfg.Auth.JWTSecret, int64(r.cfg.Auth.PresignExpiry)*3600)

	reg := provider.NewRegistry()
	reg.Register(provider.NewLocalProvider(signer))

	providerRepo := repository.NewProviderRepository(r.db)
	if err := providerRepo.EnsureLocalProvider(ctx); err != nil {
		r.logger.Warn("failed to ensure local provider", "err", err)
	}
	if records, err := providerRepo.ListEnabled(ctx); err != nil {
		r.logger.Warn("failed to load providers from database", "err", err)
	} else {
		for _, rec := range records {
			if rec.ID == "local" {
				continue
			}
			p, err := provider.FromRecord(rec, signer)
			if err != nil {
				r.logger.Warn("skipping provider", "provider_id", rec.ID, "err", err)
				continue
			}
			reg.Register(p)
		}
	}

	return playback.NewService(r.playerCfg, repository.NewLibraryRepository(r.db), reg, r.logger)
}
