package upstream

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

var (
	ErrListingNotFound   = errors.New("listing not found")
	ErrDomainUnavailable = errors.New("listing service unavailable")
)

type Listing struct {
	SellerID string
	Title    string
	ImageKey string
}

type ListingReader interface {
	ReadListing(ctx context.Context, listingID string) (Listing, error)
}

type ListingClient struct {
	client listingv1.ListingServiceClient
}

func NewListingClient(client listingv1.ListingServiceClient) *ListingClient {
	return &ListingClient{client: client}
}

func Dial(addr string) (*grpc.ClientConn, error) {
	return sdkupstream.NewClient(addr)
}

func (c *ListingClient) ReadListing(ctx context.Context, listingID string) (Listing, error) {
	res, err := c.client.GetListing(ctx, &listingv1.GetListingRequest{Id: listingID})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return Listing{}, ErrListingNotFound
		}
		return Listing{}, ErrDomainUnavailable
	}
	l := res.GetListing()
	out := Listing{SellerID: l.GetSellerId(), Title: l.GetTitle()}
	if keys := l.GetImageKeys(); len(keys) > 0 {
		out.ImageKey = keys[0]
	}
	return out, nil
}
