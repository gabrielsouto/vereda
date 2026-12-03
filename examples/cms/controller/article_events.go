package controller

import (
	"context"
	"errors"
	"log"

	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type ArticleEventsController struct{ Articles table.ArticlesTable }

type ArticleEventInput struct {
	entity.ArticleInput
	Stop bool `json:"stop"`
}

type ArticleEventReport struct {
	ID      int64    `json:"id,omitempty"`
	Slug    string   `json:"slug,omitempty"`
	Outcome string   `json:"outcome"`
	Trace   []string `json:"trace"`
}

const beforePublish = "CMS.beforePublish"

func (c ArticleEventsController) Run(ctx context.Context, input ArticleEventInput) (ArticleEventReport, error) {
	var report ArticleEventReport
	user, _ := web.Identity[entity.User](ctx)
	article, err := c.Articles.NewEntity(input.ArticleInput)
	if err != nil {
		return report, err
	}
	if article.TagString == nil || *article.TagString == "" {
		errs := validation.Errors{}
		errs.Add("tag_string", "event", "Informe uma tag para a gravação com vínculos")
		return report, errs
	}
	article.UserID = user.ID
	var app event.Bus[bool]
	app.On(beforePublish, 10, func(_ context.Context, _ *event.Event[bool]) error {
		report.Trace = append(report.Trace, "audit")
		return nil
	})
	remove := app.On(beforePublish, 5, func(_ context.Context, _ *event.Event[bool]) error {
		report.Trace = append(report.Trace, "removed")
		return nil
	})
	remove()
	app.On(beforePublish, 1, func(_ context.Context, e *event.Event[bool]) error {
		report.Trace = append(report.Trace, "guard")
		if e.Data {
			e.Stop()
		}
		return nil
	})
	stopped, err := app.Dispatch(ctx, beforePublish, input.Stop)
	if err != nil {
		return report, err
	}
	if stopped {
		report.Outcome = "blocked"
		return report, nil
	}
	c.Articles.Events = &orm.TableEvents[entity.Article]{}
	for _, name := range []string{orm.BeforeRules, orm.AfterRules, orm.BeforeSave, orm.AfterSave, orm.AfterCommit} {
		c.Articles.Events.Writes.On(name, 10, func(_ context.Context, e *event.Event[orm.WriteEvent[entity.Article]]) error {
			report.Trace = append(report.Trace, e.Name)
			return nil
		})
	}
	if err := c.Articles.Save(ctx, &article); err != nil {
		var committed *orm.PostCommitError
		if errors.As(err, &committed) {
			return report, err
		}
		log.Print(err)
		report.Outcome = "rolled_back"
		return report, nil
	}
	c.Articles.Events.Queries.On(orm.BeforeFind, 10, func(_ context.Context, e *event.Event[*orm.Query[entity.Article]]) error {
		report.Trace = append(report.Trace, e.Name)
		*e.Data = e.Data.Where(orm.Condition{SQL: "{this}.user_id = ?", Args: []any{user.ID}})
		return nil
	})
	if _, err := c.Articles.FindBySlug(ctx, article.Slug); err != nil {
		return report, err
	}
	report.ID, report.Slug, report.Outcome = article.ID, article.Slug, "committed"
	return report, nil
}
