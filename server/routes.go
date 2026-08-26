package server

import (
	"net/http"
)

func (srv *Server) publicRoute(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/auth", srv.requireApplication(http.HandlerFunc(srv.handleAuthenticate)))
	mux.Handle("POST /api/v1/auth/refresh", srv.requireApplication(http.HandlerFunc(srv.handleRefresh)))
	mux.Handle("POST /api/v1/auth/logout", srv.requireApplication(http.HandlerFunc(srv.handleLogout)))
}

func (srv *Server) privateRoute(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/me", srv.requireApplication(srv.requireUser(http.HandlerFunc(srv.handleMe))))
	mux.Handle("PATCH /api/v1/me", srv.requireApplication(srv.requireUser(http.HandlerFunc(srv.handleUpdateMe))))
}

func (srv *Server) adminRoute(mux *http.ServeMux) {
	admin := func(h http.HandlerFunc) http.Handler {
		return srv.requireAdmin(h)
	}
	mux.Handle("POST /api/v1/admin/applications", admin(srv.handleCreateApplication))
	mux.Handle("GET /api/v1/admin/applications/{id}", admin(srv.handleGetApplication))
	mux.Handle("PATCH /api/v1/admin/applications/{id}", admin(srv.handleUpdateApplication))
	mux.Handle("GET /api/v1/admin/applications/{id}/smtp-configs", admin(srv.handleListSMTPConfigs))
	mux.Handle("POST /api/v1/admin/applications/{id}/smtp-configs", admin(srv.handleCreateSMTPConfig))
	mux.Handle("GET /api/v1/admin/applications/{id}/smtp-configs/{sid}", admin(srv.handleGetSMTPConfig))
	mux.Handle("PATCH /api/v1/admin/applications/{id}/smtp-configs/{sid}", admin(srv.handleUpdateSMTPConfig))
	mux.Handle("DELETE /api/v1/admin/applications/{id}/smtp-configs/{sid}", admin(srv.handleDeleteSMTPConfig))
	mux.Handle("POST /api/v1/admin/applications/{id}/smtp-configs/{sid}/activate", admin(srv.handleActivateSMTPConfig))
	mux.Handle("PATCH /api/v1/admin/users/{id}", admin(srv.handleAdminUpdateUser))
}
