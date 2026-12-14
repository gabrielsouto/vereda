package web

import (
	"net/http"

	"github.com/gabrielsouto/vereda/event"
)

// ControllerRequest guarda a requisição e a resposta enquanto os callbacks executam.
type ControllerRequest struct {
	Request  *http.Request
	Response ControllerResponse
}

type ControllerResponse struct {
	Header http.Header
	Status int
	Body   []byte
}

// Presenter prepara o corpo após BeforeRender. A action pode devolver nil
// quando já preparou a resposta e dispensa a renderização.
type Presenter func(*ControllerRequest) error

type ControllerAction func(*ControllerRequest) (Presenter, error)

// Component registra os callbacks de um componente no ciclo do controller.
// Stop em BeforeFilter ou Startup encerra o ciclo. Stop em BeforeRender
// pula a renderização e segue para AfterFilter.
type Component struct {
	// Priority controls order in each phase. Equal priorities keep registration order.
	Priority int
	BeforeFilter event.Listener[*ControllerRequest]
	Startup      event.Listener[*ControllerRequest]
	BeforeRender event.Listener[*ControllerRequest]
	AfterFilter  event.Listener[*ControllerRequest]
}

const (
	beforeFilter = "Controller.initialize"
	startup      = "Controller.startup"
	beforeRender = "Controller.beforeRender"
	afterFilter  = "Controller.shutdown"
)

// Controller compõe componentes reutilizados por suas ações HTTP.
type Controller struct {
	events event.Bus[*ControllerRequest]
}

// NewController chama os callbacks de cada fase na ordem dos componentes.
func NewController(components ...Component) *Controller {
	c := &Controller{}
	for _, component := range components {
		for _, hook := range []struct {
			phase string
			call  event.Listener[*ControllerRequest]
		}{
			{beforeFilter, component.BeforeFilter},
			{startup, component.Startup},
			{beforeRender, component.BeforeRender},
			{afterFilter, component.AfterFilter},
		} {
			if hook.call != nil {
				c.events.On(hook.phase, component.Priority, hook.call)
			}
		}
	}
	return c
}

func (c *Controller) Handle(action ControllerAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := &ControllerRequest{
			Request:  r,
			Response: ControllerResponse{Header: make(http.Header), Status: http.StatusOK},
		}
		if err := c.run(current, action); err != nil {
			ReplyJSON(w, http.StatusOK, nil, err)
			return
		}
		response := current.Response
		for name, values := range response.Header {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		w.WriteHeader(response.Status)
		if r.Method != http.MethodHead && response.Status >= 200 && response.Status != http.StatusNoContent && response.Status != http.StatusResetContent && response.Status != http.StatusNotModified {
			w.Write(response.Body)
		}
	}
}

func (c *Controller) run(current *ControllerRequest, action ControllerAction) error {
	ctx := current.Request.Context()
	for _, phase := range []string{beforeFilter, startup} {
		if stopped, err := c.events.Dispatch(ctx, phase, current); stopped || err != nil {
			return err
		}
	}
	present, err := action(current)
	if err != nil {
		return err
	}
	if present != nil {
		stopped, err := c.events.Dispatch(ctx, beforeRender, current)
		if err != nil {
			return err
		}
		if !stopped {
			if err := present(current); err != nil {
				return err
			}
		}
	}
	_, err = c.events.Dispatch(ctx, afterFilter, current)
	return err
}
