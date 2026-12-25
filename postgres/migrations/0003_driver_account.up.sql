-- What the CSMS knows about the driver of a token, for OCPP 2.1.
--
-- balance is the money on a prepaid card (use case C17), as a decimal. It is
-- empty for a token that is no prepaid card.
-- tariff is the TariffType of the driver (use case I08) in the JSON of the
-- spec, or empty.
-- energy_transfer holds the energy transfers that the driver may use
-- (EnergyTransferModeEnumType, use case Q01), separated by commas, or empty
-- when the CSMS has no list.
ALTER TABLE reference_csms.token
    ADD COLUMN balance text NOT NULL DEFAULT ''
        CHECK (balance ~ '^(-?\d{1,12}(\.\d{1,6})?)?$'),
    ADD COLUMN tariff text NOT NULL DEFAULT ''
        CHECK (tariff = '' OR tariff IS JSON OBJECT),
    ADD COLUMN energy_transfer text NOT NULL DEFAULT '';
