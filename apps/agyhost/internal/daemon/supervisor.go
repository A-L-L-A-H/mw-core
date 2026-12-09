package daemon

import "context"

func Supervisor(ctx context.Context, s *Server) error {
	<-ctx.Done()
	return nil
}
