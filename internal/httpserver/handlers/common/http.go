package common

import (
	"strconv"
)

type Pagination struct {
	Limit  int32
	Offset int32
}

func ParseLimitOffset(limitStr, offsetStr string) (Pagination, error) {
	limit := int32(20)
	offset := int32(0)

	if limitStr != "" {
		v, err := strconv.Atoi(limitStr)
		if err != nil || v < 1 {
			return Pagination{}, errInvalid("limit")
		}
		if v > 100 {
			v = 100
		}
		limit = int32(v)
	}

	if offsetStr != "" {
		v, err := strconv.Atoi(offsetStr)
		if err != nil || v < 0 {
			return Pagination{}, errInvalid("offset")
		}
		offset = int32(v)
	}

	return Pagination{Limit: limit, Offset: offset}, nil
}

type invalidParamError struct{ param string }

func (e invalidParamError) Error() string { return "invalid " + e.param }

func errInvalid(param string) error { return invalidParamError{param: param} }

