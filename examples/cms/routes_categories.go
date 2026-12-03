package main

import (
	"net/http"
	"strconv"

	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
)

func registerCategoryRoutes(mux *http.ServeMux, db orm.Queryer, dialect orm.Dialect, protect func(http.Handler) http.Handler) map[string]bool {
	writes := make(map[string]bool)
	for _, catalog := range []struct{ path, key, lock string }{
		{"/categories", "main", "categories"},
		{"/archive/categories", "archive", "categories:archive"},
	} {
		categories := controller.CategoriesController{Tree: orm.Tree[string]{
			DB: db, Dialect: dialect, LockTable: "tree_locks",
			Scope: orm.TreeScope{Column: "tree_key", Value: catalog.key, LockName: catalog.lock},
			Projection: orm.Projection[string]{
				Name: "categories", Columns: []string{"name"}, Targets: func(name *string) []any { return []any{name} },
			},
		}}
		base := catalog.path
		mux.HandleFunc("GET "+base, web.JSON(categories.Index))
		mux.HandleFunc("GET "+base+"/{id}/path", web.JSON(controller.CategoryBranch(categories.Tree.Path)))
		mux.HandleFunc("GET "+base+"/{id}/descendants", web.JSON(controller.CategoryBranch(categories.Tree.Descendants)))
		mux.HandleFunc("GET "+base+"/verify", web.JSON(categories.Verify))
		post := func(path string, handler http.Handler) {
			writes[path] = true
			mux.Handle("POST "+path, protect(handler))
		}
		post(base, web.Created(categories.Add, func(c controller.Category) string {
			return base + "/" + strconv.FormatInt(c.ID, 10) + "/path"
		}))
		post(base+"/move", web.JSONCommand(categories.Move))
		post(base+"/reorder", web.JSONCommand(categories.Reorder))
		post(base+"/remove", web.JSONCommand(categories.Remove))
		post(base+"/recover", web.JSONCommand(categories.Recover))
	}
	return writes
}
