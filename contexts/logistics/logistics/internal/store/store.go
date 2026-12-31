package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

const OutboxTable = "outbox_events"

var (
	ErrCodeTaken = errors.New("parcel code is taken")
	errTodo      = errors.New("not implemented")
)

type MoveCommand struct {
	Code, RequestKey, ActorID, Note string
	To                              parcel.State
	Reason                          parcel.Reason
	ExpectedVersion                 int64
}

type Filter struct {
	States                 []parcel.State
	ToProvince             int32
	ShopID, Search         string
	CreatedFrom, CreatedTo *time.Time
	LateOnly, StuckOnly    bool
	Now, StuckBefore       time.Time
	Limit, Offset          int
}

type Stats struct {
	ByState                     map[parcel.State]int64
	Late, Stuck, DeliveredToday int64
}

type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (p *Postgres) Create(context.Context, string, parcel.Parcel) (bool, error) { return false, errTodo }

func (p *Postgres) Move(context.Context, MoveCommand) (parcel.Parcel, error) {
	return parcel.Parcel{}, errTodo
}

func (p *Postgres) Get(context.Context, string) (parcel.Parcel, []parcel.Event, error) {
	return parcel.Parcel{}, nil, errTodo
}

func (p *Postgres) ByOrder(context.Context, string) ([]parcel.Parcel, error) { return nil, errTodo }

func (p *Postgres) List(context.Context, Filter) ([]parcel.Parcel, error) { return nil, errTodo }

func (p *Postgres) Stats(context.Context, time.Time, time.Time, time.Time) (Stats, error) {
	return Stats{}, errTodo
}

func (p *Postgres) Erase(context.Context, string, string) error { return errTodo }

func (p *Postgres) Purge(context.Context, time.Time) error { return errTodo }
