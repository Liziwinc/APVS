package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	defaultDialTimeout = 10 * time.Second
	heartbeatInterval  = 10 * time.Second
)

// ErrClosed indicates that the connector has been closed.
var ErrClosed = errors.New("rabbitmq connector is closed")

// Connector owns a single RabbitMQ connection and re-establishes it on demand.
//
// Channels are not shared: publisher and consumer each open their own channel
// through NewChannel, because amqp.Channel is not safe for concurrent use.
type Connector struct {
	url         string
	dialTimeout time.Duration

	mu     sync.Mutex
	conn   *amqp.Connection
	closed bool
}

// NewConnector returns a connector for the given AMQP URL.
func NewConnector(url string) *Connector {
	return &Connector{
		url:         url,
		dialTimeout: defaultDialTimeout,
	}
}

// URL returns the AMQP URL used by the connector.
func (c *Connector) URL() string {
	return c.url
}

// Connect ensures that a usable connection exists.
func (c *Connector) Connect(ctx context.Context) error {
	_, err := c.connection(ctx)
	return err
}

// NewChannel opens a new channel on a live connection, reconnecting if needed.
func (c *Connector) NewChannel(ctx context.Context) (*amqp.Channel, error) {
	conn, err := c.connection(ctx)
	if err != nil {
		return nil, err
	}

	ch, err := conn.Channel()
	if err != nil {
		c.dropConnection(conn)
		return nil, fmt.Errorf("open rabbitmq channel: %w", err)
	}
	return ch, nil
}

// EnsureTopology declares the queues required by the API.
func (c *Connector) EnsureTopology(ctx context.Context) error {
	ch, err := c.NewChannel(ctx)
	if err != nil {
		return err
	}
	defer closeChannel(ch)

	if err := DeclareTopology(ch); err != nil {
		return err
	}
	return nil
}

// Close closes the shared connection. It is safe to call more than once.
func (c *Connector) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil
	}
	c.closed = true

	if c.conn == nil {
		return nil
	}

	err := c.conn.Close()
	c.conn = nil
	if err != nil && !errors.Is(err, amqp.ErrClosed) {
		return fmt.Errorf("close rabbitmq connection: %w", err)
	}
	return nil
}

func (c *Connector) connection(ctx context.Context) (*amqp.Connection, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	if c.conn != nil && !c.conn.IsClosed() {
		conn := c.conn
		c.mu.Unlock()
		return conn, nil
	}
	if c.conn != nil {
		// The previous connection is already broken; closing it is best effort.
		_ = c.conn.Close()
		c.conn = nil
	}
	c.mu.Unlock()

	// Dialing is network I/O and may take seconds. Do it without the mutex so
	// publishers and the consumer can still observe the connector state.
	conn, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		_ = conn.Close()
		return nil, ctx.Err()
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		_ = conn.Close()
		return nil, ErrClosed
	}
	// Another goroutine may have connected while this one was dialing.
	if c.conn != nil && !c.conn.IsClosed() {
		_ = conn.Close()
		return c.conn, nil
	}
	c.conn = conn
	// React to a broker-side close immediately instead of waiting for the next
	// publish to fail and reconnect.
	go c.watchConnection(conn)
	return conn, nil
}

func (c *Connector) watchConnection(conn *amqp.Connection) {
	closed := conn.NotifyClose(make(chan *amqp.Error, 1))
	err, ok := <-closed
	if !ok {
		return
	}
	c.dropConnection(conn)
	slog.Warn("rabbitmq connection closed by broker", "error", err)
}

func (c *Connector) dial(ctx context.Context) (*amqp.Connection, error) {
	config := amqp.Config{
		Heartbeat: heartbeatInterval,
		Dial: func(network, addr string) (net.Conn, error) {
			dialer := net.Dialer{Timeout: c.dialTimeout}
			conn, err := dialer.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			// Bound TLS/AMQP handshaking; the library clears this deadline
			// once the connection is open.
			if err := conn.SetDeadline(time.Now().Add(c.dialTimeout)); err != nil {
				_ = conn.Close()
				return nil, err
			}
			return conn, nil
		},
	}

	conn, err := amqp.DialConfig(c.url, config)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}
	return conn, nil
}

func (c *Connector) dropConnection(conn *amqp.Connection) {
	if conn == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != conn {
		return
	}
	// The connection is unusable by definition; the next call reconnects.
	_ = c.conn.Close()
	c.conn = nil
}

func closeChannel(ch *amqp.Channel) {
	if ch == nil {
		return
	}
	// Closing an already closed channel returns amqp.ErrClosed; cleanup errors
	// are not actionable for callers.
	_ = ch.Close()
}
