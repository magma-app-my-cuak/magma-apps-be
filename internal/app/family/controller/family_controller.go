package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func (c *familyController) createFamily(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	var req dto.CreateFamilyRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	created, err := c.familyService.CreateFamily(ctx.Context(), userID, req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusCreated, created)
}

func (c *familyController) listFamilies(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	families, err := c.familyService.ListFamilies(ctx.Context(), userID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"families": families})
}

func (c *familyController) joinFamily(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	var req dto.JoinFamilyRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	joined, err := c.familyService.JoinFamily(ctx.Context(), userID, req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, joined)
}

func (c *familyController) getFamily(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	detail, err := c.familyService.GetFamily(ctx.Context(), userID, familyID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, detail)
}

func (c *familyController) rotateInvite(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	invite, err := c.familyService.RotateInvite(ctx.Context(), userID, familyID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, invite)
}

func (c *familyController) updateMemberRole(ctx fiber.Ctx) error {
	requesterID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	targetUserID, err := parseUUIDParam(ctx, "user_id")
	if err != nil {
		return err
	}
	var req dto.UpdateMemberRoleRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	updated, err := c.familyService.UpdateMemberRole(ctx.Context(), requesterID, familyID, targetUserID, req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, updated)
}

func (c *familyController) removeMember(ctx fiber.Ctx) error {
	requesterID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	targetUserID, err := parseUUIDParam(ctx, "user_id")
	if err != nil {
		return err
	}
	status, err := c.familyService.RemoveMember(ctx.Context(), requesterID, familyID, targetUserID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, status)
}

func (c *familyController) getFamilyMap(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	members, err := c.familyService.GetFamilyMap(ctx.Context(), userID, familyID, ctx.Query("context_id"))
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"family_id": familyID, "members": members})
}

func parseUUIDParam(ctx fiber.Ctx, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(ctx.Params(key))
	if err != nil {
		return uuid.Nil, fiber.ErrBadRequest
	}
	return id, nil
}
