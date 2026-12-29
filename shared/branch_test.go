package shared

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_IsDetached(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{"(HEAD detached at a97e963)", true},
		{"（头指针在 a97e963 分离）", true},
		{"（非分支，正变基 topic）", true},
		{"（無分支，二分搜尋從 main 開始）", true},
		{"main", false},
		{"（WIP）login", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, Branch{Name: tt.name}.IsDetached())
		})
	}
}
