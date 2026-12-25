package variantoptions

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type Value struct {
	Slug  string `json:"slug"`
	Label string `json:"label"`
}

type Set struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Categories []string `json:"categories"`
	Values     []Value  `json:"values"`
}

type Group struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Sets  []Set  `json:"sets"`
}

type Options struct {
	CustomTextMaxLength int     `json:"customTextMaxLength"`
	Groups              []Group `json:"groups"`

	labels map[string]map[string]string
}

//go:embed options.json
var raw []byte

var listed = mustParse(raw)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

var groupIDs = map[listingv1.VariantOptionGroup]string{
	listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_COLOR: "color",
	listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_SIZE:  "size",
}

func List() *Options { return listed }

func GroupID(g listingv1.VariantOptionGroup) string { return groupIDs[g] }

func GroupEnum(id string) listingv1.VariantOptionGroup {
	for g, name := range groupIDs {
		if name == id {
			return g
		}
	}
	return listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_UNSPECIFIED
}

func mustParse(data []byte) *Options {
	o, err := Parse(data)
	if err != nil {
		panic(err)
	}
	return o
}

func Parse(data []byte) (*Options, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	o := &Options{labels: map[string]map[string]string{}}
	if err := dec.Decode(o); err != nil {
		return nil, fmt.Errorf("variant options: %w", err)
	}
	if o.CustomTextMaxLength < 1 {
		return nil, fmt.Errorf("variant options: customTextMaxLength is %d", o.CustomTextMaxLength)
	}
	for _, g := range o.Groups {
		if GroupEnum(g.ID) == listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_UNSPECIFIED || o.labels[g.ID] != nil {
			return nil, fmt.Errorf("variant options: group %q is unknown or repeated", g.ID)
		}
		labels := map[string]string{}
		o.labels[g.ID] = labels
		for _, s := range g.Sets {
			if len(s.Categories) == 0 {
				return nil, fmt.Errorf("variant options: set %q of %s has no category", s.ID, g.ID)
			}
			for _, v := range s.Values {
				if _, repeated := labels[v.Slug]; repeated || !slugPattern.MatchString(v.Slug) || strings.TrimSpace(v.Label) == "" {
					return nil, fmt.Errorf("variant options: value %q of %s is repeated, malformed or has no label", v.Slug, g.ID)
				}
				labels[v.Slug] = v.Label
			}
		}
	}
	return o, nil
}

func (o *Options) HasGroup(group string) bool { return o.labels[group] != nil }

func (o *Options) Label(group, slug string) (string, bool) {
	label, ok := o.labels[group][slug]
	return label, ok
}

func (o *Options) Allows(group, slug, categoryID string) bool {
	for _, g := range o.Groups {
		if g.ID != group {
			continue
		}
		for _, s := range g.Sets {
			if slices.Contains(s.Categories, categoryID) && slices.ContainsFunc(s.Values, func(v Value) bool { return v.Slug == slug }) {
				return true
			}
		}
	}
	return false
}
