package authz

const ResourceUserPortrait = "user_portrait"

var UserPortraitRead = Permission{Resource: ResourceUserPortrait, Action: ActionRead}

func init() {
	RegisterResource(ResourceDefinition{
		Resource: ResourceUserPortrait,
		LabelKey: "User portrait",
		Actions: []ActionDefinition{{
			Action:         ActionRead,
			LabelKey:       "View user portraits",
			DescriptionKey: "View account balances, model usage and billing analytics for other users.",
			DefaultRoles:   []string{BuiltInRoleAdmin},
		}},
	})
}
