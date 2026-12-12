package controller

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func bindMonitoringFilter(ctx fiber.Ctx) (dto.MonitoringFilter, error) {
	var filter dto.MonitoringFilter
	if err := ctx.Bind().Query(&filter); err != nil {
		return filter, errx.Invalid("invalid monitoring filter")
	}
	return filter, nil
}

func (c *monitoringController) dashboard(ctx fiber.Ctx) error {
	filter, err := bindMonitoringFilter(ctx)
	if err != nil {
		return err
	}
	res, err := c.monitoringService.GetDashboard(ctx.Context(), middlewares.Operator(ctx).ID, filter)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func (c *monitoringController) families(ctx fiber.Ctx) error {
	filter, err := bindMonitoringFilter(ctx)
	if err != nil {
		return err
	}
	limit, err := strconv.Atoi(ctx.Query("limit", "25"))
	if err != nil {
		return errx.Invalid("limit must be between 1 and 100")
	}
	res, err := c.monitoringService.ListFamilies(ctx.Context(), middlewares.Operator(ctx).ID, filter, limit, ctx.Query("cursor"))
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func (c *monitoringController) family(ctx fiber.Ctx) error {
	familyID, err := uuid.Parse(ctx.Params("id"))
	if err != nil {
		return errx.Invalid("invalid family ID")
	}
	filter, err := bindMonitoringFilter(ctx)
	if err != nil {
		return err
	}
	res, err := c.monitoringService.GetFamilyDetail(ctx.Context(), middlewares.Operator(ctx).ID, familyID, filter)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func (c *monitoringController) mapView(ctx fiber.Ctx) error {
	bbox, err := parseBounds(ctx.Query("bbox"))
	if err != nil {
		return err
	}
	zoom, err := strconv.Atoi(ctx.Query("zoom", "0"))
	if err != nil {
		return errx.Invalid("zoom must be between 0 and 24")
	}
	filter, err := bindMonitoringFilter(ctx)
	if err != nil {
		return err
	}
	res, err := c.monitoringService.GetMap(ctx.Context(), middlewares.Operator(ctx).ID, filter, bbox, zoom)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func parseBounds(value string) (dto.MonitoringBounds, error) {
	if value == "" {
		return dto.MonitoringBounds{-180, -90, 180, 90}, nil
	}
	var bbox dto.MonitoringBounds
	parts := strings.Split(value, ",")
	if len(parts) != len(bbox) {
		return bbox, errx.Invalid("bbox requires west,south,east,north")
	}
	for i, part := range parts {
		v, err := strconv.ParseFloat(part, 64)
		maxCoordinate := 180.0
		if i%2 == 1 {
			maxCoordinate = 90
		}
		if err != nil || !(v >= -maxCoordinate && v <= maxCoordinate) {
			return bbox, errx.Invalid("invalid bbox coordinate")
		}
		bbox[i] = v
	}
	if bbox[0] >= bbox[2] || bbox[1] >= bbox[3] {
		return bbox, errx.Invalid("invalid bbox extent")
	}
	return bbox, nil
}
