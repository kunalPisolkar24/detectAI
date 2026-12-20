export const SUBSCRIPTION_MANAGEMENT_TEXT = {
  success: {
    cancelScheduled: {
      title: "Cancellation scheduled",
      description: "Premium access continues until the end of the current period.",
    },
    cancelImmediate: {
      title: "Subscription canceled",
      description: "Premium access has ended.",
    },
    pauseScheduled: {
      title: "Pause scheduled",
      description: "Your subscription will pause at the end of the current period.",
    },
    pauseImmediate: {
      title: "Subscription paused",
      description: "Premium access is paused.",
    },
    resumeImmediate: {
      title: "Subscription resumed",
      description: "Your subscription is active again.",
    },
    resumeScheduled: {
      title: "Resume scheduled",
      description: "Your subscription will resume on the date you picked.",
    },
    removed: {
      title: "Scheduled change undone",
      description: "Your subscription will continue without the scheduled change.",
    },
  },
  lockedDescription:
    "This subscription already has a scheduled change. Undo it before making another change.",
  invalidDescription: "Please check the dates and try again.",
  invalidGenericDescription: "That change isn't valid for this subscription. Please try again.",
  failedDescription: "Unable to update your subscription. Please try again.",
} as const
