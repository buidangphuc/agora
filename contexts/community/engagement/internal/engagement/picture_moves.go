package engagement

import (
	"context"
	"errors"
	"fmt"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

const pictureMoveBatch = 100

func (p *Pictures) Move(ctx context.Context, reviewID string) error {
	if p == nil {
		return nil
	}
	_, err := p.move(ctx, reviewID)
	return err
}

func (p *Pictures) MoveDue(ctx context.Context) (int, error) {
	var (
		moved int
		after string
		errs  []error
	)
	for {
		due, err := p.repo.UnsettledReviewPictures(ctx, after, pictureMoveBatch)
		if err != nil {
			return moved, errors.Join(append(errs, fmt.Errorf("list reviews with pictures to move: %w", err))...)
		}
		for _, id := range due {
			after = id
			done, err := p.move(ctx, id)
			if err != nil {
				errs = append(errs, fmt.Errorf("review %s: %w", id, err))
			}
			if done {
				moved++
			}
		}
		if len(due) < pictureMoveBatch {
			return moved, errors.Join(errs...)
		}
	}
}

func (p *Pictures) move(ctx context.Context, reviewID string) (bool, error) {
	moved := false
	err := p.repo.WithReviewPictures(ctx, reviewID, func(r store.ReviewPictures, save func(string) error) error {
		want := store.PicturesPublic
		if r.Hidden {
			want = store.PicturesPrivate
		}
		if len(r.Keys) == 0 || r.Location == want {
			return nil
		}
		if r.Hidden || r.Location != store.PicturesClearing {
			if err := save(store.PicturesMoving); err != nil {
				return err
			}
		}
		var err error
		if r.Hidden {
			err = p.takeDown(ctx, r.Keys, save)
		} else {
			err = p.putBack(ctx, r.Keys, save)
		}
		moved = err == nil
		return err
	})
	return moved, err
}

func (p *Pictures) takeDown(ctx context.Context, keys []string, save func(string) error) error {
	var copied []string
	for _, key := range keys {
		_, err := p.hidden.Stat(ctx, key)
		if errors.Is(err, objects.ErrNotFound) {
			err = p.hidden.Copy(ctx, p.review, key)
		}
		if errors.Is(err, objects.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrPictureStorage, err)
		}
		copied = append(copied, key)
	}
	for _, key := range copied {
		if err := p.review.Delete(ctx, key); err != nil {
			return fmt.Errorf("%w: %w", ErrPictureStorage, err)
		}
	}
	return save(store.PicturesPrivate)
}

func (p *Pictures) putBack(ctx context.Context, keys []string, save func(string) error) error {
	var copied []string
	for _, key := range keys {
		err := p.review.Copy(ctx, p.hidden, key)
		if errors.Is(err, objects.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrPictureStorage, err)
		}
		copied = append(copied, key)
	}
	if err := save(store.PicturesClearing); err != nil {
		return err
	}
	for _, key := range copied {
		if err := p.hidden.Delete(ctx, key); err != nil {
			return fmt.Errorf("%w: %w", ErrPictureStorage, err)
		}
	}
	return save(store.PicturesPublic)
}
