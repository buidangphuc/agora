package upstream

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdkupstream "github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/upstream"

	listingv1 "github.com/buidangphuc/team-chat/generated/platform/listing/v1"
)

var (
	ErrListingNotFound   = errors.New("listing not found")
	ErrDomainUnavailable = errors.New("listing service unavailable")
)

type ListingOwner interface {
	OwnerOf(ctx context.Context, listingID string) (sellerID string, err error)
}

type DomainOwners struct {
	client listingv1.ListingServiceClient
}

func NewListingOwner(client listingv1.ListingServiceClient) *DomainOwners {
	return &DomainOwners{client: client}
}

func Dial(addr string) (*grpc.ClientConn, error) {
	return sdkupstream.NewClient(addr)
}

func (d *DomainOwners) OwnerOf(ctx context.Context, listingID string) (string, error) {
	res, err := d.client.GetListing(ctx, &listingv1.GetListingRequest{Id: listingID})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return "", ErrListingNotFound
		}
		return "", ErrDomainUnavailable
	}
	return res.GetListing().GetSellerId(), nil
}
