package execx

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

type concurrentWriter struct {
	io.Writer
	mutex sync.Mutex
}

func (c *concurrentWriter) Write(p []byte) (int, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.Writer.Write(p)
}

// ErrNoCmd is returned when a pipeline is created with no commands.
var ErrNoCmd = errors.New("NoCmd")

// pipedCmd orchestrates the execution of multiple commands,
// connecting the stdout of one command to the stdin of the next command.
type pipedCmd struct {
	cmds []*exec.Cmd
	// stdin for the first command.
	stdin io.Reader
	// stdout for the last command.
	stdout io.Writer
	// stderr for all commands.
	stderr io.Writer
}

func newPipedCmd(cmd ...*exec.Cmd) (*pipedCmd, error) {
	if len(cmd) == 0 {
		return nil, ErrNoCmd
	}
	return &pipedCmd{
		cmds: cmd,
	}, nil
}

func (p *pipedCmd) Start() error {
	if len(p.cmds) == 1 {
		c := p.cmds[0]
		c.Stdin = p.stdin
		c.Stdout = p.stdout
		c.Stderr = p.stderr
		return c.Start()
	}

	var (
		stdout io.Reader
		stderr io.Writer
	)
	if p.stderr != nil {
		stderr = &concurrentWriter{Writer: p.stderr}
	}

	for i, c := range p.cmds {
		c.Stderr = stderr

		switch i {
		case 0:
			c.Stdin = p.stdin
			outPipe, err := c.StdoutPipe()
			if err != nil {
				return fmt.Errorf("%w: failed to create stdout pipe of cmds[%d]", err, i)
			}
			stdout = outPipe
		case len(p.cmds) - 1:
			c.Stdin = stdout
			c.Stdout = p.stdout
		default:
			c.Stdin = stdout
			outPipe, err := c.StdoutPipe()
			if err != nil {
				return fmt.Errorf("%w: failed to create stdout pipe of cmds[%d]", err, i)
			}
			stdout = outPipe
		}
	}

	var startedCmds []*exec.Cmd
	for i, c := range p.cmds {
		if err := c.Start(); err != nil {
			_ = p.killCmds(startedCmds...)
			_ = p.waitCmds(startedCmds...)
			return fmt.Errorf("%w: failed to start cmds[%d]", err, i)
		}
		startedCmds = append(startedCmds, c)
	}

	return nil
}

func (pipedCmd) waitCmds(cmd ...*exec.Cmd) error {
	var errs []error
	for i, c := range cmd {
		if err := c.Wait(); err != nil {
			errs = append(errs, fmt.Errorf("%w: failed to wait cmds[%d]", err, i))
		}
	}
	return errors.Join(errs...)
}

func (pipedCmd) killCmds(cmd ...*exec.Cmd) error {
	var errs []error
	for i, c := range cmd {
		if x := c.Process; x != nil {
			if err := x.Kill(); err != nil {
				errs = append(errs, fmt.Errorf("%w: failed to kill cmds[%d]", err, i))
			}
		}
	}
	return errors.Join(errs...)
}

func (p *pipedCmd) Wait() error {
	return p.waitCmds(p.cmds...)
}
