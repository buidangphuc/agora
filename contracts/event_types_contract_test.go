package proto_test

import (
	"go/ast"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	_ "github.com/buidangphuc/agora/packages/go/gen/platform/ai/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/recommendation/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

const generatedPlatform = "github.com/buidangphuc/agora/packages/go/gen/platform/"

var (
	contractName       = regexp.MustCompile(`^platform\.[a-z_]+\.v\d+\.[A-Za-z]\w*$`)
	contractPrefix     = regexp.MustCompile(`^platform\.[a-z_]+\.v\d+\.$`)
	messageName        = regexp.MustCompile(`^([A-Z][a-z]+){2,}$`)
	quotedContractName = regexp.MustCompile(`["'](platform\.[a-z_]+\.v\d+\.[A-Za-z]\w*)["']`)
)

var consumedOverKafka = map[string][]string{
	"contexts/ai/ai": {
		"platform.identity.v1.UserErased",
	},
	"contexts/ai/eval": {
		"platform.identity.v1.UserErased",
	},
	"contexts/ai/recsys": {
		"platform.analytics.v1.TrackingEvent",
		"platform.identity.v1.UserErased",
	},
	"contexts/analytics/analytics": {
		"platform.analytics.v1.TrackingEvent",
		"platform.engagement.v1.FavoriteAdded",
		"platform.engagement.v1.FavoriteRemoved",
		"platform.engagement.v1.ReviewCreated",
		"platform.engagement.v1.SellerFollowed",
		"platform.engagement.v1.SellerUnfollowed",
		"platform.identity.v1.UserErased",
		"platform.listing.v1.ListingChanged",
		"platform.order.v1.OrderPaidEvent",
		"platform.order.v1.UndoDecided",
	},
	"contexts/catalog/listing": {
		"platform.identity.v1.UserErased",
		"platform.identity.v1.UserStatusChanged",
	},
	"contexts/catalog/search": {
		"platform.engagement.v1.ListingRatingChanged",
		"platform.identity.v1.UserErased",
		"platform.listing.v1.ListingChanged",
		"platform.listing.v1.ListingStockChanged",
		"platform.order.v1.ListingSalesChanged",
	},
	"contexts/community/engagement": {
		"platform.identity.v1.UserErased",
		"platform.listing.v1.ListingChanged",
	},
	"contexts/growth/promotion": {
		"platform.identity.v1.UserErased",
		"platform.identity.v1.UserRegistered",
		"platform.referral.v1.ReferralAttributed",
		"platform.referral.v1.ReferralRejected",
	},
	"contexts/growth/referral": {
		"platform.identity.v1.UserErased",
		"platform.identity.v1.UserRegistered",
		"platform.order.v1.OrderCompleted",
		"platform.order.v1.OrderReturnsClosed",
	},
	"contexts/identity/verification": {
		"platform.identity.v1.UserErased",
	},
	"contexts/logistics/logistics": {
		"platform.identity.v1.UserErased",
		"platform.order.v1.OrderShipped",
	},
	"contexts/messaging/chat": {
		"platform.identity.v1.UserErased",
	},
	"contexts/messaging/notification": {
		"platform.chat.v1.ChatMessage",
		"platform.identity.v1.AccountMailRequested",
		"platform.identity.v1.UserErased",
		"platform.listing.v1.ListingChanged",
		"platform.listing.v1.ListingStockChanged",
		"platform.logistics.v1.ParcelMoved",
		"platform.order.v1.OrderCompleted",
		"platform.order.v1.OrderPaidEvent",
		"platform.order.v1.OrderPlaced",
		"platform.order.v1.OrderShipped",
		"platform.order.v1.ReturnChanged",
		"platform.order.v1.UndoDecided",
		"platform.order.v1.UndoProgressed",
		"platform.payment.v1.PayoutChanged",
		"platform.payment.v1.SellerBalanceChanged",
		"platform.payment.v1.UnmatchedMoneyChanged",
	},
	"contexts/ordering/order": {
		"platform.engagement.v1.DisputeResolved",
		"platform.identity.v1.UserErased",
		"platform.identity.v1.UserStatusChanged",
		"platform.logistics.v1.ParcelMoved",
		"platform.payment.v1.PaymentSettled",
		"platform.payment.v1.UndoMoneyChanged",
	},
	"contexts/payment/payment": {
		"platform.identity.v1.UserErased",
		"platform.order.v1.OrderCompleted",
		"platform.order.v1.OrderPaidEvent",
		"platform.order.v1.OrderPlaced",
		"platform.order.v1.OrderReturnsClosed",
		"platform.order.v1.UndoDecided",
		"platform.order.v1.UndoMoneyRepeated",
		"platform.order.v1.UndoProgressed",
	},
	"contexts/shop/shop": {
		"platform.identity.v1.UserErased",
	},
	"edge/gateway": {
		"platform.identity.v1.SessionRevoked",
	},
}

type nameSet map[string]map[string]bool

func (s nameSet) add(unit, name string) {
	if s[unit] == nil {
		s[unit] = map[string]bool{}
	}
	s[unit][name] = true
}

func unitOf(dir string) string {
	parts := strings.Split(strings.TrimPrefix(dir, "../"), "/")
	size := 3
	if parts[0] == "edge" {
		size = 2
	}
	return strings.Join(parts[:min(size, len(parts))], "/")
}

func isService(name string) bool {
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(name))
	if err != nil {
		return false
	}
	_, ok := d.(protoreflect.ServiceDescriptor)
	return ok
}

func eventTypesInGo(t *testing.T) (named, built nameSet, stampsByDescriptor map[string]bool) {
	t.Helper()
	named, built, stampsByDescriptor = nameSet{}, nameSet{}, map[string]bool{}
	for _, pkg := range productionPackages(t, "../contexts", "../edge") {
		unit := unitOf(pkg.dir)
		prefixes, messages := map[string]bool{}, map[string]bool{}
		for _, file := range pkg.files {
			imports := importsByName(file)
			ast.Inspect(file, func(n ast.Node) bool {
				if e, ok := n.(ast.Expr); ok {
					name, _ := pkg.text(e)
					switch {
					case contractName.MatchString(name) && !isService(name):
						named.add(unit, name)
					case contractPrefix.MatchString(name):
						prefixes[name] = true
					case messageName.MatchString(name):
						messages[name] = true
					}
				}
				switch n := n.(type) {
				case *ast.SelectorExpr:
					if n.Sel.Name == "FullName" {
						stampsByDescriptor[unit] = true
					}
				case *ast.CompositeLit:
					sel, ok := n.Type.(*ast.SelectorExpr)
					if !ok || len(n.Elts) == 0 {
						return true
					}
					alias, ok := sel.X.(*ast.Ident)
					if !ok {
						return true
					}
					if path, ok := strings.CutPrefix(imports[alias.Name], generatedPlatform); ok {
						built.add(unit, "platform."+strings.ReplaceAll(path, "/", ".")+"."+sel.Sel.Name)
					}
				}
				return true
			})
		}
		for prefix := range prefixes {
			for message := range messages {
				named.add(unit, prefix+message)
			}
		}
	}
	return named, built, stampsByDescriptor
}

func addEventTypesInPython(t *testing.T, named nameSet) {
	t.Helper()
	err := filepath.WalkDir("../contexts", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"node_modules", ".venv", "tests", "gen", "_pb", "build"}, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".py") || strings.HasSuffix(path, "_pb2.py") || strings.HasSuffix(path, "_pb2_grpc.py") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range quotedContractName.FindAllStringSubmatch(string(src), -1) {
			if !isService(m[1]) {
				named.add(unitOf(filepath.ToSlash(filepath.Dir(path))), m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEveryEventTypeInCodeNamesAContractMessageWithAProducer(t *testing.T) {
	named, built, stampsByDescriptor := eventTypesInGo(t)
	producers := map[string][]string{}
	for unit, messages := range built {
		for name := range messages {
			if named[unit][name] || stampsByDescriptor[unit] {
				producers[name] = append(producers[name], unit)
			}
		}
	}
	addEventTypesInPython(t, named)

	for _, unit := range slices.Sorted(maps.Keys(named)) {
		for _, name := range slices.Sorted(maps.Keys(named[unit])) {
			d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(name))
			if err != nil {
				t.Errorf("%s uses the event type %s, which is not in the contracts", unit, name)
				continue
			}
			if _, ok := d.(protoreflect.MessageDescriptor); !ok {
				t.Errorf("%s uses the event type %s, which is not a message", unit, name)
				continue
			}
			if len(producers[name]) == 0 {
				t.Errorf("%s uses the event type %s, which no service produces", unit, name)
			}
		}
	}
	for unit, names := range consumedOverKafka {
		for _, name := range names {
			if !named[unit][name] {
				t.Errorf("%s does not name %s, so it ignores that event", unit, name)
			}
		}
	}
}
