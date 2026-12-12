import type { PricingPlan } from "../../interfaces";
import type { BillingCycle } from "../../types";

export interface BillingToggleProps {
  value: BillingCycle;
  onChange: (value: BillingCycle) => void;
}

export interface FeatureListProps {
  features: readonly string[];
  className?: string;
}

export interface SegmentedControlOption<T extends string> {
  value: T;
  label: string;
  badge?: string;
}

export interface SegmentedControlProps<T extends string> {
  value: T;
  options: readonly SegmentedControlOption<T>[];
  onChange: (value: T) => void;
  className?: string;
}

export interface PricingCardPriceProps {
  plan: PricingPlan;
  billingCycle: BillingCycle;
}

export interface PricingCardProps {
  plan: PricingPlan;
  billingCycle: BillingCycle;
}
