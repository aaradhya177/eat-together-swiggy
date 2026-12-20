package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"eat-together/backend/internal/domain"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const Source = "Local Swiggy MCP development fixture"

type FoodProvider interface {
	SearchRestaurants(context.Context, string) ([]domain.Restaurant, error)
	GetMenu(context.Context, string) (domain.Menu, error)
	Integration() Integration
}

type Integration struct {
	Source   string   `json:"source"`
	Protocol string   `json:"protocol"`
	Tools    []string `json:"tools"`
	Calls    uint64   `json:"calls"`
}

type MCPProvider struct {
	serverSession *mcp.ServerSession
	clientSession *mcp.ClientSession
	tools         []string
	calls         atomic.Uint64
}

type searchInput struct {
	Query     string  `json:"query"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type menuInput struct {
	RestaurantID string  `json:"restaurantId"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
}

type searchData struct {
	Restaurants []domain.Restaurant `json:"restaurants"`
	Dishes      []string            `json:"dishes"`
	Query       string              `json:"query"`
	HasMore     bool                `json:"hasMore"`
}

type envelope[T any] struct {
	Success bool `json:"success"`
	Data    T    `json:"data"`
}

var fixtures = []domain.Menu{
	{Restaurant: domain.Restaurant{ID: "pizza-house", Name: "Pizza House", Cuisines: []string{"Italian", "Pizza"}, DeliveryTimeMinutes: 25, DeliveryTimeRange: "20–30 min", DistanceKm: 1.8, AvailabilityStatus: "OPEN", ImageKey: "pizza"}, Categories: []domain.Category{{Name: "Pizza favourites", Items: []domain.Item{
		{ID: "margherita", Name: "Margherita pizza", Description: "Tomato, mozzarella and basil", PricePaise: 19900, InStock: true, Veg: true},
		{ID: "corn", Name: "Sweet corn pizza", Description: "Mozzarella and golden corn", PricePaise: 22900, InStock: true, Veg: true},
		{ID: "garlic", Name: "Garlic bread", Description: "Toasted with herb butter", PricePaise: 11900, InStock: true, Veg: true},
	}}}},
	{Restaurant: domain.Restaurant{ID: "biryani-kitchen", Name: "Biryani Kitchen", Cuisines: []string{"Biryani", "North Indian"}, DeliveryTimeMinutes: 43, DeliveryTimeRange: "35–50 min", DistanceKm: 4.2, AvailabilityStatus: "OPEN", ImageKey: "biryani"}, Categories: []domain.Category{{Name: "Handi specials", Items: []domain.Item{
		{ID: "chicken", Name: "Chicken dum biryani", Description: "Slow-cooked basmati and chicken", PricePaise: 24900, InStock: true},
		{ID: "veg-biryani", Name: "Veg dum biryani", Description: "Seasonal vegetables and basmati", PricePaise: 19900, InStock: true, Veg: true},
		{ID: "raita", Name: "Boondi raita", Description: "Chilled yoghurt", PricePaise: 4900, InStock: true, Veg: true},
	}}}},
	{Restaurant: domain.Restaurant{ID: "wok-express", Name: "Wok Express", Cuisines: []string{"Asian", "Bowls"}, DeliveryTimeMinutes: 27, DeliveryTimeRange: "22–32 min", DistanceKm: 2.2, AvailabilityStatus: "OPEN", ImageKey: "wok"}, Categories: []domain.Category{{Name: "Wok bowls", Items: []domain.Item{
		{ID: "noodles", Name: "Veg hakka noodles", Description: "Wok-tossed noodles and vegetables", PricePaise: 17900, InStock: true, Veg: true},
		{ID: "rice", Name: "Chicken fried rice", Description: "Rice, chicken and spring onions", PricePaise: 21900, InStock: true},
	}}}},
	{Restaurant: domain.Restaurant{ID: "busy-tandoor", Name: "Busy Tandoor", Cuisines: []string{"North Indian", "Tandoor"}, DeliveryTimeMinutes: 43, DeliveryTimeRange: "25–65 min", DistanceKm: 4.8, AvailabilityStatus: "OPEN", ImageKey: "tandoor"}, Categories: []domain.Category{{Name: "From the tandoor", Items: []domain.Item{
		{ID: "paneer", Name: "Paneer tikka wrap", Description: "Grilled paneer and chutney", PricePaise: 20900, InStock: true, Veg: true},
		{ID: "kebab", Name: "Chicken kebab meal", Description: "Tandoori chicken with flatbread", PricePaise: 27900, InStock: true},
	}}}},
}

func NewMCP(ctx context.Context) (*MCPProvider, error) {
	s := mcp.NewServer(&mcp.Implementation{Name: "swiggy-food-local-fixtures", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "search_restaurants", Description: "Search local fixture restaurants with nominal delivery estimates"}, func(_ context.Context, _ *mcp.CallToolRequest, in searchInput) (*mcp.CallToolResult, envelope[searchData], error) {
		out := searchData{Restaurants: []domain.Restaurant{}, Dishes: []string{}, Query: in.Query}
		q := strings.ToLower(strings.TrimSpace(in.Query))
		for _, menu := range fixtures {
			if q == "" || strings.Contains(strings.ToLower(menu.Restaurant.Name+" "+strings.Join(menu.Restaurant.Cuisines, " ")), q) {
				out.Restaurants = append(out.Restaurants, menu.Restaurant)
			}
		}
		return nil, envelope[searchData]{Success: true, Data: out}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_restaurant_menu", Description: "Get a local fixture restaurant's menu"}, func(_ context.Context, _ *mcp.CallToolRequest, in menuInput) (*mcp.CallToolResult, envelope[domain.Menu], error) {
		for _, menu := range fixtures {
			if menu.Restaurant.ID == in.RestaurantID {
				return nil, envelope[domain.Menu]{Success: true, Data: menu}, nil
			}
		}
		return nil, envelope[domain.Menu]{}, errors.New("restaurant not found")
	})
	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, t1, nil)
	if err != nil {
		return nil, err
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "eat-together-go", Version: "1.0.0"}, nil)
	cs, err := c.Connect(ctx, t2, nil)
	if err != nil {
		ss.Close()
		return nil, err
	}
	p := &MCPProvider{serverSession: ss, clientSession: cs}
	list, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		p.Close()
		return nil, err
	}
	for _, tool := range list.Tools {
		p.tools = append(p.tools, tool.Name)
	}
	return p, nil
}

func (p *MCPProvider) Close() { p.clientSession.Close(); p.serverSession.Close() }

func (p *MCPProvider) Integration() Integration {
	return Integration{Source: Source, Protocol: "MCP SDK · in-memory JSON-RPC", Tools: p.tools, Calls: p.calls.Load()}
}

func call[T any](ctx context.Context, p *MCPProvider, name string, args any) (T, error) {
	var zero T
	res, err := p.clientSession.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return zero, err
	}
	p.calls.Add(1)
	if res.IsError {
		return zero, fmt.Errorf("MCP tool %s returned an error", name)
	}
	data, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return zero, err
	}
	var out envelope[T]
	if err := json.Unmarshal(data, &out); err != nil {
		return zero, err
	}
	if !out.Success {
		return zero, fmt.Errorf("MCP tool %s returned no successful data", name)
	}
	return out.Data, nil
}

func (p *MCPProvider) SearchRestaurants(ctx context.Context, q string) ([]domain.Restaurant, error) {
	d, err := call[searchData](ctx, p, "search_restaurants", searchInput{Query: q, Latitude: 12.97, Longitude: 77.59})
	return d.Restaurants, err
}

func (p *MCPProvider) GetMenu(ctx context.Context, id string) (domain.Menu, error) {
	d, err := call[domain.Menu](ctx, p, "get_restaurant_menu", menuInput{RestaurantID: id, Latitude: 12.97, Longitude: 77.59})
	if err == nil && (d.Restaurant.ID != id || d.Restaurant.DeliveryTimeMinutes <= 0 || d.Restaurant.AvailabilityStatus != "OPEN") {
		err = errors.New("restaurant unavailable or missing ETA")
	}
	return d, err
}

// Uncertainty is a synthetic planner input, never a percentile inferred from MCP's ETA range.
func Sigma(id string) float64 {
	switch id {
	case "pizza-house":
		return .14
	case "biryani-kitchen":
		return .16
	case "busy-tandoor":
		return .35
	default:
		return .13
	}
}
