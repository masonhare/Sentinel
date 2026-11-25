import React, { cloneElement, isValidElement, useId, useState, type ReactNode } from "react";
import { Badge } from "../ui";
import { riskTone } from "../format";
import {
  PROTOCOL_DEFINITIONS,
  DEVICE_CATEGORY_EXPLANATIONS,
  RISK_CRITERIA,
} from "./tooltipDefinitions";
import "./Tooltip.css";

export { PROTOCOL_DEFINITIONS, DEVICE_CATEGORY_EXPLANATIONS, RISK_CRITERIA };

export interface TooltipProps {
  content?: ReactNode;
  term?: string;
  category?: string;
  severity?: string;
  children?: ReactNode;
  position?: "top" | "bottom" | "left" | "right";
  className?: string;
  id?: string;
}

export default function Tooltip({
  content,
  term,
  category,
  severity,
  children,
  position = "top",
  className = "",
  id,
}: TooltipProps) {
  const generatedId = useId();
  const tooltipId = id || generatedId;
  const [isVisible, setIsVisible] = useState(false);

  // Determine explanation text
  let resolvedContent: ReactNode = content;
  if (!resolvedContent) {
    if (term && PROTOCOL_DEFINITIONS[term]) {
      resolvedContent = PROTOCOL_DEFINITIONS[term];
    } else if (category && DEVICE_CATEGORY_EXPLANATIONS[category]) {
      resolvedContent = DEVICE_CATEGORY_EXPLANATIONS[category];
    } else if (severity && RISK_CRITERIA[severity.toLowerCase()]) {
      resolvedContent = RISK_CRITERIA[severity.toLowerCase()];
    }
  }

  if (!resolvedContent) {
    return <>{children}</>;
  }

  const show = () => setIsVisible(true);
  const hide = () => setIsVisible(false);
  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Escape") {
      setIsVisible(false);
    }
  };

  return (
    <span
      className={`sentinel-tooltip-wrapper ${className}`}
      onMouseEnter={show}
      onMouseLeave={hide}
      onFocus={show}
      onBlur={hide}
      onKeyDown={handleKeyDown}
    >
      {isValidElement(children) ? (() => {
        const childElement = children as React.ReactElement<{ "aria-describedby"?: string }>;
        return cloneElement(childElement, {
          "aria-describedby": isVisible
            ? tooltipId
            : childElement.props?.["aria-describedby"] || undefined,
        });
      })() : children ? (
        <span
          className="sentinel-tooltip-target"
          aria-describedby={isVisible ? tooltipId : undefined}
          tabIndex={typeof children === "string" ? 0 : undefined}
        >
          {children}
        </span>
      ) : (
        <button
          type="button"
          className="sentinel-tooltip-trigger"
          aria-label={`Explanation for ${term || category || severity || "item"}`}
          aria-describedby={isVisible ? tooltipId : undefined}
          onClick={(e) => {
            e.stopPropagation();
            setIsVisible((v) => !v);
          }}
        >
          <span aria-hidden="true">ℹ</span>
        </button>
      )}

      {isVisible && (
        <span
          role="tooltip"
          id={tooltipId}
          className={`sentinel-tooltip-bubble sentinel-tooltip-${position}`}
        >
          {resolvedContent}
        </span>
      )}
    </span>
  );
}

export function ProtocolTooltip({
  term,
  protocol,
  children,
  position = "top",
}: {
  term?: string;
  protocol?: string;
  children?: ReactNode;
  position?: "top" | "bottom" | "left" | "right";
}) {
  const proto = protocol || term || "";
  const definition =
    PROTOCOL_DEFINITIONS[proto] ||
    PROTOCOL_DEFINITIONS[proto.toUpperCase()] ||
    PROTOCOL_DEFINITIONS[proto.toLowerCase()] ||
    `Network protocol: ${proto}`;

  return (
    <Tooltip content={definition} term={proto} position={position}>
      {children || <span className="sentinel-term-inline">{proto}</span>}
    </Tooltip>
  );
}

export function CategoryTooltip({
  category,
  children,
  position = "top",
}: {
  category: string;
  children?: ReactNode;
  position?: "top" | "bottom" | "left" | "right";
}) {
  const explanation =
    DEVICE_CATEGORY_EXPLANATIONS[category] ||
    DEVICE_CATEGORY_EXPLANATIONS[category.toLowerCase()] ||
    `Device category: ${category}`;

  return (
    <span className="category-explainer">
      <Tooltip content={explanation} category={category} position={position}>
        <span className="sentinel-term-inline">{children || category}</span>
      </Tooltip>
    </span>
  );
}

export function SeverityBadge({
  risk,
  severity,
  children,
  position = "top",
}: {
  risk?: string;
  severity?: string;
  children?: ReactNode;
  position?: "top" | "bottom" | "left" | "right";
}) {
  const actualRisk = risk || severity || "low";
  const normRisk = actualRisk.toLowerCase();
  const explanation =
    RISK_CRITERIA[normRisk] || `Risk severity level: ${actualRisk}`;

  return (
    <Tooltip content={explanation} severity={normRisk} position={position}>
      <Badge tone={riskTone(normRisk)} title={explanation}>
        {children || actualRisk.toUpperCase()}
      </Badge>
    </Tooltip>
  );
}
