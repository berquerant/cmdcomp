package execx_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/berquerant/cmdcomp/pkg/execx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPipeline(t *testing.T) {
	tests := []struct {
		name    string
		cmds    [][]string
		stdin   string
		want    string
		wantErr error
		anyErr  bool
	}{
		{
			name:    "empty commands",
			cmds:    nil,
			wantErr: execx.ErrNoCmd,
		},
		{
			name:  "single command",
			cmds:  [][]string{{"tr", "a-z", "A-Z"}},
			stdin: "hello\n",
			want:  "HELLO\n",
		},
		{
			name: "multi-stage pipeline",
			cmds: [][]string{
				{"tr", "a-z", "A-Z"},
				{"tr", "E", "3"},
				{"tr", "O", "0"},
			},
			stdin: "hello\n",
			want:  "H3LL0\n",
		},
		{
			name: "command failure",
			cmds: [][]string{
				{"sh", "-c", "echo ok"},
				{"sh", "-c", "exit 1"},
			},
			anyErr: true,
		},
		{
			name: "start failure kills started command",
			cmds: [][]string{
				{"sleep", "5"},
				{"nonexistent-cmdcomp-test-binary"},
			},
			anyErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			cmds := make([]*execx.Cmd, len(tc.cmds))
			for i, args := range tc.cmds {
				cmds[i] = execx.NewCmd(tmpDir, args...)
			}

			p := execx.NewPipedCmd(context.Background(), tmpDir, strings.NewReader(tc.stdin), cmds...)
			err := p.Run(context.Background())

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			if tc.anyErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			got, readErr := os.ReadFile(p.Path())
			require.NoError(t, readErr)
			assert.Equal(t, tc.want, string(got))
		})
	}
}

func TestPipelineCancel(t *testing.T) {
	tmpDir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	p := execx.NewPipedCmd(
		ctx,
		tmpDir,
		strings.NewReader(""),
		execx.NewCmd(tmpDir, "sleep", "5"),
		execx.NewCmd(tmpDir, "cat"),
	)
	err := p.Run(ctx)
	require.Error(t, err)
}
