package domain

import (
	"errors"
	"fmt"
	"strings"
)

func Label(v int) error { return errors.New(strings.ToUpper(fmt.Sprintf("%d", v))) }
