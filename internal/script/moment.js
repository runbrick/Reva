(function (global) {
    "use strict";

    const units = {
        y: "year", M: "month", w: "week", W: "isoWeek", d: "day",
        h: "hour", m: "minute", s: "second", ms: "millisecond"
    };
    const elapsed = { hour: 3600000, minute: 60000, second: 1000, millisecond: 1 };
    const months = "January February March April May June July August September October November December".split(" ");
    const weekdays = "Sunday Monday Tuesday Wednesday Thursday Friday Saturday".split(" ");
    const formatToken = /\[[^\]]*\]|\\.|YYYY|YY|MMMM|MMM|MM?|DD?|dddd|ddd|dd?|HH?|hh?|mm?|ss?|SSS|SS|S|ZZ?|A|a|X|x/g;

    function unitName(unit) {
        if (Object.hasOwn(units, unit)) return units[unit];
        const name = String(unit).toLowerCase().replace(/s$/, "");
        if (name === "isoweek") return "isoWeek";
        if (["year", "month", "week", "day"].includes(name) || Object.hasOwn(elapsed, name)) return name;
        throw new RangeError("Unsupported moment unit: " + unit);
    }

    function Moment(date, utc) {
        this._date = date;
        this._utc = utc;
    }

    function get(moment, field) {
        return moment._date["get" + (moment._utc ? "UTC" : "") + field]();
    }

    function set(moment, field, ...values) {
        moment._date["set" + (moment._utc ? "UTC" : "") + field](...values);
    }

    function rounded(amount) {
        return Math.sign(amount) * Math.round(Math.abs(amount));
    }

    Moment.prototype.add = function (amount, unit) {
        unit = unitName(unit);
        if (unit === "year" || unit === "month") {
            const day = get(this, "Date");
            const month = get(this, "Month") + rounded(amount * (unit === "year" ? 12 : 1));
            set(this, "Month", month + 1, 0);
            set(this, "Date", Math.min(day, get(this, "Date")));
        } else if (unit === "day" || unit === "week" || unit === "isoWeek") {
            const days = rounded(amount * (unit === "day" ? 1 : 7));
            set(this, "Date", get(this, "Date") + days);
        } else {
            this._date.setTime(this.valueOf() + amount * elapsed[unit]);
        }
        return this;
    };

    Moment.prototype.subtract = function (amount, unit) { return this.add(-amount, unit); };
    Moment.prototype.startOf = function (unit) {
        unit = unitName(unit);
        switch (unit) {
            case "year": set(this, "Month", 0);
            // Calendar units also reset the smaller fields.
            case "month": set(this, "Date", 1); break;
            case "week": set(this, "Date", get(this, "Date") - get(this, "Day")); break;
            case "isoWeek": set(this, "Date", get(this, "Date") - (get(this, "Day") + 6) % 7); break;
        }
        switch (unit) {
            case "year": case "month": case "week": case "isoWeek": case "day":
                set(this, "Hours", 0, 0, 0, 0); break;
            case "hour": set(this, "Minutes", 0, 0, 0); break;
            case "minute": set(this, "Seconds", 0, 0); break;
            case "second": set(this, "Milliseconds", 0); break;
        }
        return this;
    };
    Moment.prototype.endOf = function (unit) {
        unit = unitName(unit);
        return this.startOf(unit).add(1, unit).subtract(1, "ms");
    };

    Moment.prototype.clone = function () { return moment(this); };
    Moment.prototype.utc = function () { this._utc = true; return this; };
    Moment.prototype.local = function () { this._utc = false; return this; };
    Moment.prototype.valueOf = function () { return this._date.getTime(); };
    Moment.prototype.unix = function () { return Math.floor(this.valueOf() / 1000); };
    Moment.prototype.isValid = function () { return !isNaN(this.valueOf()); };
    Moment.prototype.toDate = function () { return new Date(this.valueOf()); };
    Moment.prototype.toISOString = function () { return this._date.toJSON(); };
    Moment.prototype.toJSON = Moment.prototype.toISOString;
    Moment.prototype.format = function (pattern) {
        if (!this.isValid()) return "Invalid date";
        const pad = (n, width = 2) => String(n).padStart(width, "0");
        const year = get(this, "FullYear"), month = get(this, "Month");
        const day = get(this, "Date"), weekday = get(this, "Day");
        const hour = get(this, "Hours"), minute = get(this, "Minutes"), second = get(this, "Seconds");
        const ms = pad(get(this, "Milliseconds"), 3);
        const offset = this._utc ? 0 : -this._date.getTimezoneOffset();
        const zone = (offset < 0 ? "-" : "+") + pad(Math.floor(Math.abs(offset) / 60)) + ":" + pad(Math.abs(offset) % 60);
        const tokens = {
            YYYY: (year < 0 ? "-" : "") + pad(Math.abs(year), 4), YY: pad(year % 100),
            M: month + 1, MM: pad(month + 1), MMM: months[month].slice(0, 3), MMMM: months[month],
            D: day, DD: pad(day), d: weekday, dd: weekdays[weekday].slice(0, 2),
            ddd: weekdays[weekday].slice(0, 3), dddd: weekdays[weekday],
            H: hour, HH: pad(hour), h: hour % 12 || 12, hh: pad(hour % 12 || 12),
            m: minute, mm: pad(minute), s: second, ss: pad(second),
            S: ms.slice(0, 1), SS: ms.slice(0, 2), SSS: ms,
            A: hour < 12 ? "AM" : "PM", a: hour < 12 ? "am" : "pm",
            Z: zone, ZZ: zone.replace(":", ""), X: this.unix(), x: this.valueOf()
        };
        return (pattern || (this._utc ? "YYYY-MM-DDTHH:mm:ss[Z]" : "YYYY-MM-DDTHH:mm:ssZ"))
            .replace(formatToken, token => token[0] === "[" ? token.slice(1, -1) :
                token[0] === "\\" ? token.slice(1) : tokens[token]);
    };

    function make(value, utc) {
        if (value instanceof Moment) return new Moment(value.toDate(), utc || value._utc);
        if (typeof value === "string") {
            const iso = /^(\d{4})-(\d{2})-(\d{2})(?=$|[T ])/.exec(value);
            if (iso) {
                const year = Number(iso[1]), month = Number(iso[2]) - 1, day = Number(iso[3]);
                const calendar = new Date(0);
                calendar.setUTCFullYear(year, month, day);
                if (calendar.getUTCMonth() !== month || calendar.getUTCDate() !== day) {
                    return new Moment(new Date(NaN), utc);
                }
                // A date without a time starts at midnight in the chosen zone.
                if (value.length === iso[0].length) value += "T00:00:00";
                if (utc && !/(?:Z|[+-]\d{2}:?\d{2})$/i.test(value)) value += "Z";
            }
        }
        return new Moment(value === undefined ? new Date() : new Date(value === null ? NaN : value), utc);
    }

    function moment(value) { return make(value, false); }
    moment.utc = value => make(value, true);
    moment.unix = seconds => moment(seconds * 1000);
    moment.isMoment = value => value instanceof Moment;
    global.moment = moment;
})(this);
