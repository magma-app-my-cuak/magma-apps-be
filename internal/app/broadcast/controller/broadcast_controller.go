package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/session"
)

func (c *broadcastController) createPreview(ctx fiber.Ctx) error {
	operator := middlewares.Operator(ctx)
	var req dto.BroadcastPreviewRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	res, err := c.broadcastService.CreatePreview(ctx.Context(), operator.ID, req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusCreated, res)
}

func (c *broadcastController) confirm(ctx fiber.Ctx) error {
	operator := middlewares.Operator(ctx)
	var req dto.BroadcastConfirmRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	res, err := c.broadcastService.ConfirmBroadcast(ctx.Context(), operator.ID, session.OperatorToken(ctx), ctx.Get("Idempotency-Key"), req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusAccepted, res)
}

func (c *broadcastController) getBatch(ctx fiber.Ctx) error {
	operator := middlewares.Operator(ctx)
	batchID, err := uuid.Parse(ctx.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	res, err := c.broadcastService.GetBroadcastBatch(ctx.Context(), operator.ID, batchID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}
