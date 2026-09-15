package redis

import (
	"context"
	"fmt"

	goredis "github.com/redis/go-redis/v9"
)

type Client struct {
	*goredis.Client
}

func Open(url, token string) (*Client, error) {
	// Upstash Redis usually requires TLS and uses the URL as the address, token as the password.
	// We'll configure options manually.
	
	opt, err := goredis.ParseURL(url)
	if err != nil {
		// If it's not a redis:// URL, it might just be a host:port.
		opt = &goredis.Options{
			Addr:     url,
			Password: token,
			// Enable TLS if not local
		}
	} else {
		if token != "" {
			opt.Password = token
		}
	}

	client := goredis.NewClient(opt)
	return &Client{client}, nil
}

func (c *Client) PingCheck(ctx context.Context) error {
	if err := c.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis: ping: %w", err)
	}
	return nil
}
