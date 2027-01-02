package listing

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

var (
	ErrVariantOptionInvalid = errors.New("invalid variant options")
	ErrVariantTextInvalid   = errors.New("invalid custom variant text")
)

const variantNameSeparator = " / "

func withVariantOptions(l store.Listing) (store.Listing, error) {
	l.Variants = slices.Clone(l.Variants)
	for i := range l.Variants {
		v := &l.Variants[i]
		options, name, err := resolveOptions(v.Options, l.CategoryID)
		if err != nil {
			return store.Listing{}, err
		}
		v.Options, v.Name = options, name
	}
	return l, nil
}

func resolveOptions(sent []store.VariantOption, categoryID string) ([]store.VariantOption, string, error) {
	if len(sent) == 0 {
		return nil, "", fmt.Errorf("%w: a variant needs a color or a size", ErrVariantOptionInvalid)
	}
	list := variantoptions.List()
	options := make([]store.VariantOption, 0, len(sent))
	labels := map[string]string{}
	for _, o := range sent {
		if _, repeated := labels[o.Group]; repeated || !list.HasGroup(o.Group) {
			return nil, "", fmt.Errorf("%w: a group is unknown or repeated", ErrVariantOptionInvalid)
		}
		label, _ := list.Label(o.Group, o.Value)
		if o.Value == "" {
			o.CustomText = strings.TrimSpace(o.CustomText)
			label = o.CustomText
			if n := utf8.RuneCountInString(label); n < 1 || n > list.CustomTextMaxLength || strings.ContainsFunc(label, unicode.IsControl) {
				return nil, "", fmt.Errorf("%w: %w: a custom %s needs 1 to %d characters and no control character", ErrVariantOptionInvalid, ErrVariantTextInvalid, o.Group, list.CustomTextMaxLength)
			}
		} else if !list.Allows(o.Group, o.Value, categoryID) {
			return nil, "", fmt.Errorf("%w: the %s is not on the list of the category", ErrVariantOptionInvalid, o.Group)
		}
		labels[o.Group] = label
		options = append(options, o)
	}
	order := func(group string) int {
		return slices.IndexFunc(list.Groups, func(g variantoptions.Group) bool { return g.ID == group })
	}
	slices.SortFunc(options, func(a, b store.VariantOption) int { return cmp.Compare(order(a.Group), order(b.Group)) })
	names := make([]string, len(options))
	for i, o := range options {
		names[i] = labels[o.Group]
	}
	return options, strings.Join(names, variantNameSeparator), nil
}
